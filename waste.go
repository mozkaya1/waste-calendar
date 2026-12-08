package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultZipCode     = "1431EX"
	defaultHouseNumber = "72"
	companyCode        = "800bf8d7-6dd1-4490-ba9d-b419d6dc8a45"
	cacheTTL           = 15 * time.Minute // 15 Minute caching for clients.
)

type CalendarResponse struct {
	Status      bool   `json:"status"`
	LocationId  any    `json:"LocationId"`
	AddressZip  string `json:"AddressZip"`
	HouseNumber string `json:"HouseNumber"`
	Street      any    `json:"Street"`
	City        any    `json:"City"`
	Community   any    `json:"Community"`
	Data        []Box  `json:"dataList"`
}

type LocId struct {
	Status bool             `json:"status"`
	Data   []map[string]any `json:"dataList"`
}

type Box struct {
	Type  string   `json:"_pickupTypeText"`
	Dates []string `json:"pickupDates"`
}

type WasteStatusResponse struct {
	Status           bool              `json:"status"`
	LocationId       string            `json:"locationId"`
	AddressZip       string            `json:"addressZip"`
	HouseNumber      string            `json:"houseNumber"`
	Street           string            `json:"street"`
	City             string            `json:"city"`
	Community        string            `json:"community"`
	CheckedDate      string            `json:"checkedDate"`
	TomorrowDate     string            `json:"tomorrowDate"`
	PaperTomorrow    bool              `json:"paperTomorrow"`
	GreenTomorrow    bool              `json:"greenTomorrow"`
	GreyTomorrow     bool              `json:"greyTomorrow"`
	BranchesTomorrow bool              `json:"branchesTomorrow"`
	NextPaperDate    string            `json:"nextPaperDate,omitempty"`
	NextDates        map[string]string `json:"nextDates"`
	TomorrowTypes    []string          `json:"tomorrowTypes"`
}

type WasteCategoryView struct {
	Key           string
	Label         string
	DutchLabel    string
	BadgeClass    string
	AccentHex     string
	Icon          string
	NextDate      string
	NextFormatted string
	DaysUntil     int
	IsTomorrow    bool
	IsToday       bool
	UpcomingDates []DateItemView
}

type DateItemView struct {
	Raw       string
	Formatted string
	Weekday   string
	DaysUntil int
	IsToday   bool
	IsTom     bool
}

type PortalViewData struct {
	Zip         string
	HouseNumber string
	Error       string
	Location    *CalendarResponse
	Status      *WasteStatusResponse
	Categories  []WasteCategoryView
	HostURL     string
	LastUpdated string
}

type cacheEntry struct {
	data      *CalendarResponse
	expiresAt time.Time
}

var (
	httpClient = &http.Client{Timeout: 15 * time.Second}
	cacheMu    sync.RWMutex
	calCache   = map[string]cacheEntry{}
)

func normalizeZip(z string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(z), " ", ""))
}

func extractParams(r *http.Request) (string, string) {
	q := r.URL.Query()
	zip := normalizeZip(q.Get("zip"))
	if zip == "" {
		zip = defaultZipCode
	}
	num := strings.TrimSpace(q.Get("number"))
	if num == "" {
		num = defaultHouseNumber
	}
	return zip, num
}

func postRequestClient(payload string, targetURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, targetURL, bytes.NewBufferString(payload))
	if err != nil {
		return nil, err
	}
	/// Mocking Client to Fetch Source Data .....
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	req.Header.Set("language", "nl_NL")
	req.Header.Set("X-Api-Key", "3f09dfa3-7933-485a-b7bd-893c28a8a0b1")
	req.Header.Set("X-Api-Hash", "338907df711a4d424d33a1b114d865eb")
	req.Header.Set("X-Instance-ID", `"90718_800bf8d7-6dd1-4490-ba9d-b419d6dc8a45"`)
	req.Header.Set("X-App-Version", "3.5.1")
	req.Header.Set("X-Module-Name", "calendarGeneric")
	req.Header.Set("Origin", "https://www.meerlanden.nl")
	req.Header.Set("Referer", "https://www.meerlanden.nl/")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:159.0) Gecko/20100101 Firefox/159.0")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en,en-US;q=0.9")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("upstream status %d for %s", resp.StatusCode, targetURL)
	}

	return io.ReadAll(resp.Body)
}

func fetchCalendar(zip, houseNum string) (*CalendarResponse, error) {
	cacheKey := zip + "|" + houseNum
	cacheMu.RLock()
	if entry, ok := calCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		cacheMu.RUnlock()
		return entry.data, nil
	}
	cacheMu.RUnlock()

	locURL := "https://wasteprod2api.ximmio.com/api/GetAddress" // Location Resolve from Zip Code and House number ...
	locPayload := fmt.Sprintf(`{"companyCode": "%s", "PostCode": "%s", "HouseNumber": "%s"}`, companyCode, zip, houseNum)

	locationBody, err := postRequestClient(locPayload, locURL)
	if err != nil {
		return nil, fmt.Errorf("address lookup failed: %w", err)
	}

	var locResp LocId
	if err := json.Unmarshal(locationBody, &locResp); err != nil {
		return nil, fmt.Errorf("failed to decode address response: %w", err)
	}

	if !locResp.Status || len(locResp.Data) == 0 {
		return nil, fmt.Errorf("no address found for %s %s", zip, houseNum)
	}

	rawUniqueID, ok := locResp.Data[0]["UniqueId"]
	if !ok || rawUniqueID == nil {
		return nil, errors.New("UniqueId missing from address response")
	}
	uniqueAddressID := fmt.Sprint(rawUniqueID)

	now := time.Now()
	startDate := fmt.Sprintf("%d-01-01", now.Year())
	endDate := fmt.Sprintf("%d-01-01", now.Year()+2)

	calURL := "https://wasteprod2api.ximmio.com/api/GetCalendar"
	calPayload := fmt.Sprintf(`{
		"companyCode": "%s",
		"uniqueAddressID": "%s",
		"startDate": "%s",
		"endDate": "%s"
	}`, companyCode, uniqueAddressID, startDate, endDate)

	calendarBody, err := postRequestClient(calPayload, calURL)
	if err != nil {
		return nil, fmt.Errorf("calendar lookup failed: %w", err)
	}

	calResp := &CalendarResponse{
		AddressZip:  zip,
		HouseNumber: houseNum,
		LocationId:  uniqueAddressID,
		Street:      locResp.Data[0]["Street"],
		City:        locResp.Data[0]["City"],
		Community:   locResp.Data[0]["Community"],
	}

	if err := json.Unmarshal(calendarBody, calResp); err != nil {
		return nil, fmt.Errorf("failed to decode calendar response: %w", err)
	}

	cacheMu.Lock()
	calCache[cacheKey] = cacheEntry{
		data:      calResp,
		expiresAt: time.Now().Add(cacheTTL),
	}
	cacheMu.Unlock()

	return calResp, nil
}

func normalizePickupDate(raw string, loc *time.Location) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, trimmed, loc); err == nil {
			y, m, d := t.In(loc).Date()
			return time.Date(y, m, d, 0, 0, 0, 0, loc), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized pickup date format: %q", raw)
}

func buildWasteStatus(cal *CalendarResponse, now time.Time) (*WasteStatusResponse, error) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		return nil, fmt.Errorf("failed to load Europe/Amsterdam timezone: %w", err)
	}

	localNow := now.In(loc)
	y, m, d := localNow.Date()
	todayMidnight := time.Date(y, m, d, 0, 0, 0, 0, loc)
	checkedDate := todayMidnight.Format("2006-01-02")
	tomorrowDate := todayMidnight.AddDate(0, 0, 1).Format("2006-01-02")

	status := &WasteStatusResponse{
		Status:        cal.Status,
		LocationId:    fmt.Sprint(cal.LocationId),
		AddressZip:    cal.AddressZip,
		HouseNumber:   cal.HouseNumber,
		Street:        fmt.Sprint(cal.Street),
		City:          fmt.Sprint(cal.City),
		Community:     fmt.Sprint(cal.Community),
		CheckedDate:   checkedDate,
		TomorrowDate:  tomorrowDate,
		NextDates:     map[string]string{},
		TomorrowTypes: []string{},
	}

	for _, box := range cal.Data {
		wasteType := strings.ToUpper(strings.TrimSpace(box.Type))
		for _, rawDate := range box.Dates {
			dt, err := normalizePickupDate(rawDate, loc)
			if err != nil {
				return nil, err
			}
			dayStr := dt.Format("2006-01-02")

			if dayStr == tomorrowDate {
				status.TomorrowTypes = append(status.TomorrowTypes, wasteType)
				switch wasteType {
				case "PAPER":
					status.PaperTomorrow = true
				case "GREEN":
					status.GreenTomorrow = true
				case "GREY":
					status.GreyTomorrow = true
				case "BRANCHES":
					status.BranchesTomorrow = true
				}
			}

			if !dt.Before(todayMidnight) {
				if prev, exists := status.NextDates[wasteType]; !exists || dayStr < prev {
					status.NextDates[wasteType] = dayStr
				}
				if wasteType == "PAPER" && (status.NextPaperDate == "" || dayStr < status.NextPaperDate) {
					status.NextPaperDate = dayStr
				}
			}
		}
	}

	return status, nil
}

func buildPortalView(r *http.Request, zip, houseNum string) PortalViewData {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost:8080"
	}
	baseURL := fmt.Sprintf("%s://%s", scheme, host)

	view := PortalViewData{
		Zip:         zip,
		HouseNumber: houseNum,
		HostURL:     baseURL,
		LastUpdated: time.Now().Format("15:04:05"),
	}

	cal, err := fetchCalendar(zip, houseNum)
	if err != nil {
		view.Error = err.Error()
		return view
	}

	status, err := buildWasteStatus(cal, time.Now())
	if err != nil {
		view.Error = err.Error()
		return view
	}

	loc, _ := time.LoadLocation("Europe/Amsterdam")
	nowLocal := time.Now().In(loc)
	todayMidnight := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)

	type catMeta struct {
		Label      string
		DutchLabel string
		Badge      string
		Accent     string
		Icon       string
		Order      int
	}
	meta := map[string]catMeta{
		"PAPER":    {"Paper & Cardboard", "Oud Papier", "badge-paper", "#38bdf8", "bi-newspaper", 1},
		"GREEN":    {"Organic / GFT", "Groente, Fruit & Tuin", "badge-green", "#22c55e", "bi-tree-fill", 2},
		"GREY":     {"Residual Waste", "Restafval", "badge-grey", "#94a3b8", "bi-trash3-fill", 3},
		"BRANCHES": {"Garden Branches", "Snoeiafval / Takken", "badge-branches", "#f59e0b", "bi-flower1", 4},
	}

	var categories []WasteCategoryView
	for _, box := range cal.Data {
		key := strings.ToUpper(strings.TrimSpace(box.Type))
		m, ok := meta[key]
		if !ok {
			m = catMeta{key, key, "badge-grey", "#a78bfa", "bi-recycle", 99}
		}

		var future []DateItemView
		for _, raw := range box.Dates {
			dt, err := normalizePickupDate(raw, loc)
			if err != nil || dt.Before(todayMidnight) {
				continue
			}
			days := int(dt.Sub(todayMidnight).Hours() / 24)
			future = append(future, DateItemView{
				Raw:       dt.Format("2006-01-02"),
				Formatted: dt.Format("02 Jan 2006"),
				Weekday:   dt.Format("Monday"),
				DaysUntil: days,
				IsToday:   days == 0,
				IsTom:     days == 1,
			})
		}

		// Sort ascending by date
		for i := 0; i < len(future); i++ {
			for j := i + 1; j < len(future); j++ {
				if future[j].Raw < future[i].Raw {
					future[i], future[j] = future[j], future[i]
				}
			}
		}

		cat := WasteCategoryView{
			Key:        key,
			Label:      m.Label,
			DutchLabel: m.DutchLabel,
			BadgeClass: m.Badge,
			AccentHex:  m.Accent,
			Icon:       m.Icon,
			DaysUntil:  -1,
		}

		if len(future) > 0 {
			cat.NextDate = future[0].Raw
			cat.NextFormatted = future[0].Formatted
			cat.DaysUntil = future[0].DaysUntil
			cat.IsToday = future[0].IsToday
			cat.IsTomorrow = future[0].IsTom
			limit := len(future)
			if limit > 6 {
				limit = 6
			}
			cat.UpcomingDates = future[:limit]
		}

		categories = append(categories, cat)
	}

	for i := 0; i < len(categories); i++ {
		for j := i + 1; j < len(categories); j++ {
			oi, okI := meta[categories[i].Key]
			oj, okJ := meta[categories[j].Key]
			if (!okI && okJ) || (okI && okJ && oj.Order < oi.Order) {
				categories[i], categories[j] = categories[j], categories[i]
			}
		}
	}

	view.Location = cal
	view.Status = status
	view.Categories = categories
	return view
}
