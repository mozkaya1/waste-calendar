# Musti's Waste Calendar Microservice Portal for Nederland/NL

![waste-calendar](./static/pic-selected-261207-2213-20.png)

A neat Go microservice with an **HTMX + Bootstrap 5** web portal and JSON API for Meerlanden waste collection schedules, designed for dynamic address lookups and **Home Assistant** Telegram notifications.
It is time to quit boring Meerlanden Website.

## Author / Source Code: [github@mozkaya1/waste-calendar](https://github.com/mozkaya1/waste-calendar)

## Features

- **Dynamic Address Lookup (`?zip=...&number=...`)**: Query any supported postcode and house number across both the web UI and JSON endpoints.
- **HTMX Live Schedule Updates**: Search addresses smoothly without full page reloads while keeping the URL in sync.
- **Home Assistant Integration (`/waste/status`)**: Provides `paperTomorrow`, `greenTomorrow`, `greyTomorrow`, `tomorrowTypes`, and `nextDates` calculated in `Europe/Amsterdam` local time.
- **15-Minute In-Memory Cache**: Reduces repeated upstream calls to the Meerlanden API.
- **Multi-Arch Docker & CI/CD**: Includes a multi-stage `Dockerfile`, `docker-compose.yml`, and GitHub Actions workflow using Docker Build Cloud.
- **Kubernetes Deployment / ArgoCD sync** : Apply integration folders...

## Project Structure

```bash
wasteflow/
├── argocd-integration
│   └── waste-calendar-argocd.yaml
├── .github
│   └── workflows
│       └── deploy-cloud.yaml
├── docker-compose.yml
├── dockerfile
├── go.mod
├── handlers.go
├── home-assistant-integration
│   ├── automations.yaml
│   └── home-assistant-conf.yaml
├── main.go
├── k8s-integration
│   ├── deployment.yaml
│   └── node-port.yaml
├── static
│   ├── argo-cd.png
│   ├── pic-selected-261207-2213-20.png
│   ├── pic-selected-261207-2214-05.png
│   ├── pic-selected-261207-2214-20.png
│   └── pic-selected-261207-2214-31.png
├── templates
│   └── portal.html
└── waste.go
```

## Quick Start

### Run Locally

```bash
go mod init waste-api
go run .
```

Open `http://localhost:8080/?zip=1431EX&number=72` in your browser. (Set your ZipCode/House Number)

### Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `LISTEN_ADDR` | `:8080` | HTTP listen address and port |
| `TZ` | `Europe/Amsterdam` | Container timezone |

## API & Web Routes

| Route | Method | Description |
| :--- | :--- | :--- |
| `/` | `GET` | Full Bootstrap + HTMX portal view |
| `/partials/schedule` | `GET` | HTMX partial HTML for schedule cards, address metadata, and HA YAML |
| `/waste/status` | `GET` | JSON status endpoint for Home Assistant polling |
| `/calendar` | `GET` | Full calendar JSON response for the address |
| `/health` | `GET` | Healthcheck endpoint returning `{"status":"ok"}` |

Example request:

```bash
curl -s "http://localhost:8080/waste/status?zip=1431EX&number=72"
```

## Home Assistant & Telegram Setup

### 1. REST Sensor (`configuration.yaml`)

You can also copy a pre-filled sensor snippet for any postcode and house number directly from the portal:

```yaml
rest:
  - resource: "http://<your-wasteflow-host>:8080/waste/status?zip=1431EX&number=72"
    scan_interval: 3600
    sensor:
      - name: "Paper Waste Tomorrow"
        unique_id: paper_waste_tomorrow_1431ex_72
        value_template: "{{ value_json.paperTomorrow | bool }}"
        json_attributes:
          - nextPaperDate
          - nextDates
          - tomorrowTypes
          - street
          - city
```

### 2. Telegram Automation (`automations.yaml`)

```yaml
alias: Notify Day Before Paper Waste Collection
description: Sends a Telegram reminder the evening before PAPER pickup
triggers:
  - trigger: time
    at: "19:00:00"
conditions:
  - condition: state
    entity_id: sensor.paper_waste_tomorrow
    state: "True"
actions:
  - action: notify.telegram
    data:
      title: "Paper Waste Tomorrow"
      message: >
        Reminder: PAPER waste pickup is tomorrow ({{ state_attr('sensor.paper_waste_tomorrow', 'nextPaperDate') }}).
mode: single
```
![telegram](./static/telegram.png)

## Docker & GitHub Actions

### Run with Docker Compose

```bash
docker compose up -d --build
curl -s http://localhost:8080/health
```

## Kubernetes / ArgoCD Actions

### Run apply commands for relevant `yaml` files.

```bash

kubectl apply -f k8s-integration/*
kubectl apply -f argocd-integration/*

```


## Screenshots 
![waste1](./static/pic-selected-261207-2214-05.png)
![waste2](./static/pic-selected-261207-2214-20.png)
![waste3](./static/pic-selected-261207-2214-31.png)
![argocd](./static/argo-cd.png)
