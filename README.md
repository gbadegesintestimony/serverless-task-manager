# AWS 02: Serverless Task Manager API

A learning project using **API Gateway HTTP API → AWS Lambda (Go) → DynamoDB**, with IAM permissions and CloudWatch observability.

> **Verification status:** This repository contains example source and test guidance. Cloud deployment, runtime health, permissions, cleanup, and any incident claims must be verified by the owner before marking PASS.

## Architecture

```mermaid
flowchart LR
    U[Client / PowerShell] --> G[API Gateway HTTP API]
    G --> L[Go Lambda]
    L --> D[(DynamoDB aws02-tasks)]
    L -. logs .-> C[CloudWatch Logs]
    G -. access logs .-> C
    I[IAM execution role] -. permits table operations .-> L
```

## Services and responsibilities

| Service              | Purpose                                                    |
| -------------------- | ---------------------------------------------------------- |
| API Gateway HTTP API | Routes HTTP requests to Lambda                             |
| AWS Lambda           | Executes Go request-handling and validation logic          |
| DynamoDB             | Stores task records keyed by string `id`                   |
| IAM                  | Grants Lambda limited DynamoDB data actions and log writes |
| CloudWatch           | Holds logs and reports operational metrics                 |

## Endpoints

| Method | Path          | Successful response                                       |
| ------ | ------------- | --------------------------------------------------------- |
| GET    | `/health`     | 200; handler health only, not database health             |
| POST   | `/tasks`      | 201; new task                                             |
| GET    | `/tasks`      | 200; `tasks` and `has_more` (limited scan, no pagination) |
| GET    | `/tasks/{id}` | 200; task, or 404 when missing                            |
| PUT    | `/tasks/{id}` | 200; updated task, or 404 when missing                    |
| DELETE | `/tasks/{id}` | 204, or 404 when missing                                  |

Task fields: `id`, `title` (1-120 chars), `description` (up to 500 chars), `status` (`pending`, `in_progress`, `completed`).

## Reproduce locally

From `backend` on Windows PowerShell:

```powershell
go mod tidy
go test -v ./...
go install github.com/aws/aws-lambda-go/cmd/build-lambda-zip@latest
$env:GOOS='linux'; $env:GOARCH='arm64'; $env:CGO_ENABLED='0'
go build -tags lambda.norpc -o bootstrap .
& (Join-Path (go env GOPATH) 'bin\build-lambda-zip.exe') -o lambda.zip bootstrap
```

Deploy ZIP to existing `aws02-task-manager-api` Lambda (`provided.al2023`, ARM64). Set `TASKS_TABLE=aws02-tasks` and attach only table-specific DynamoDB permissions plus CloudWatch logging. Configure API Gateway HTTP API routes using Lambda proxy payload 2.0.

## Final checks and documentation

- Follow [Phase 5–6 walkthrough](docs/PHASES-5-6.md)
- Record actual results in [Test results](docs/TEST-RESULTS.md)
- Record real and simulated incidents separately in [Troubleshooting](docs/TROUBLESHOOTING.md)
- Test your endpoints using [PowerShell verification script](scripts/Test-TaskApi.ps1)
- Redact screenshots and place in `evidence/`

## Security and limitations

**Public test API, no authentication.** Use synthetic task data only; don't use this as a production multi-user task manager. IAM controls Lambda-to-DynamoDB permissions, **not** client identity. Rate limits help limit requests but do not provide authentication or guarantee a cost cap. `GET /tasks` uses a scan limited to 50 evaluated items, without real pagination or ownership checks. Implement authentication, authorization, proper pagination and alerting for production use.

## Costs and cleanup

Inspect AWS Budgets/Cost Explorer. Review API Gateway, Lambda, DynamoDB and CloudWatch spending. When finished, delete the HTTP API, Lambda function, DynamoDB table, dedicated CloudWatch log groups, and any lab-only IAM role/policy. Keep shared roles, logs and resources. See [walkthrough](docs/PHASES-5-6.md).

## What I learned

- Event-driven serverless APIs
- HTTP route matching and Lambda proxy responses
- DynamoDB primary keys and conditional writes
- Principle of least privilege for service identities
- API access logs versus Lambda execution logs
- HTTP status testing, incident reporting, and cost-conscious cleanup

Medium: https://medium.com/@testyfresh/building-a-serverless-task-manager-api-with-golang-and-aws-from-architecture-to-deployment-23702be76ac1?postPublishedType=initial
