# Metrics for Prometheus

`GET /metrics` answers in the text format of [Prometheus](https://prometheus.io/). As everywhere, a token is required. It needs
only the permission `metrics:view`, which administrators can give to a service token under **Administration → API tokens**.
The settings of the API apply here too: if the API is off or limited to some addresses, so are the metrics.

No metric contains names, email addresses, numbers of cases or other personal data. Every label has only a few fixed values.

## What is measured

| Metric | Labels | Meaning |
|---|---|---|
| `surrwerk_tickets_open` | `lane`, `status` | Tickets that are not closed |
| `surrwerk_tickets_overdue` | `lane` | The same, past their due date |
| `surrwerk_failed_steps` | | Automatic steps that failed and wait for IT |
| `surrwerk_cases` | `type`, `status` | Running, completed and cancelled cases |
| `surrwerk_timers_waiting` | | Steps that wait for a point in time |
| `surrwerk_case_duration_seconds` | `type` | Histogram: duration of completed cases |
| `surrwerk_ticket_duration_seconds` | `lane` | Histogram: duration of completed tickets |
| `surrwerk_http_requests_total` | `area`, `method`, `status` | Requests. `area` is page, api, scim, static, metrics or health |
| `surrwerk_http_request_duration_seconds` | `area`, `method` | Histogram: duration of requests |
| `surrwerk_ldap_errors_total` | `operation` | Failed calls of Active Directory. A wrong password does not count |
| `surrwerk_database_errors_total` | | Failed transactions |
| `surrwerk_database_up` | | 1 if the database has answered this request |
| `surrwerk_sign_ins_total` | `type`, `result` | Attempts to sign in with a local, domain or SSO account |
| `surrwerk_ad_last_sync_timestamp_seconds` | | Last complete synchronisation. It is missing until the first one since the start, and with the simulated directory |
| `surrwerk_build_info` | `version`, `goversion` | Always 1 |

The usual metrics of Go (`go_…`) and of the process (`process_…`) are included. The state of the process comes from the
database at every request, so it is right after a restart. The counters start again at 0, which Prometheus expects.

The token is checked in the database first. If the database is down, the answer is therefore usually an error instead of
`surrwerk_database_up 0`; Prometheus then reports the target as down (`up == 0`).

## Configuration of Prometheus

Save the token in a file that only Prometheus can read. It must not be in the configuration itself.

```yaml
scrape_configs:
  - job_name: surrwerk-tickets
    scheme: https
    scrape_interval: 60s
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/surrwerk-token
    tls_config:
      ca_file: /etc/prometheus/surrwerk-ca.crt   # only for a certificate of your own CA
    static_configs:
      - targets: ["srv01.surrwerk.local:8443"]

rule_files:
  - surrwerk-rules.yml
```

Useful alerts in `surrwerk-rules.yml`:

```yaml
groups:
  - name: surrwerk
    rules:
      - alert: SurrwerkStepFailed
        expr: surrwerk_failed_steps > 0
        for: 15m
        annotations:
          summary: An automatic step waits for IT
      - alert: SurrwerkDirectoryNotSynchronised
        expr: time() - surrwerk_ad_last_sync_timestamp_seconds > 3600
        annotations:
          summary: Domain accounts were not synchronised for an hour
      - alert: SurrwerkManyFailedSignIns
        expr: sum(increase(surrwerk_sign_ins_total{result="failure"}[10m])) > 50
        annotations:
          summary: Unusually many failed sign-ins
```
