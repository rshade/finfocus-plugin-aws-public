# Contract: CostParseService (CloudFormation `cfn`)

**Feature**: `037-cloudformation-parsing` | **Date**: 2026-12-09 | **Spec**: [../spec.md](../spec.md)

## 1. Discovery Contract (`GetPluginInfo`)

Both the regional plugin binary (`AWSPublicPlugin`) and the multi-region router (`router.Plugin`) advertise CloudFormation parsing identically:

- **Capability**: `PLUGIN_CAPABILITY_COST_PARSE` (`19`) included in `GetPluginInfoResponse.Capabilities`.
- **Metadata keys**:
  - `parse_formats`: `"cfn"`
  - `parse_input_modes`: `"content,path"`
  - `parse_max_input_bytes`: `"1048576"` (1 MiB)
- **Router handling**: `router.Plugin` serves `CostParseService/Parse` directly in-process without launching or forwarding to a region child binary.
- **Standalone type resolution (`ResolveResourceTypes`)**: `TypeRegistry` also registers `SOURCE_FORMAT_CLOUDFORMATION` with all supported `AWS::*` and SAM shorthand mappings from [cfn-resource-mappings.md](cfn-resource-mappings.md).

## 2. RPC Contract (`finfocus.v1.CostParseService/Parse`)

### Request (`pbc.ParseRequest`)

```json
{
  "format": "cfn",
  "files": {
    "files": [
      {
        "path": "infra/app.yaml",
        "content": "<base64-encoded YAML or JSON>"
      }
    ]
  },
  "options": {
    "parameters": {
      "AWS::Region": "us-east-1",
      "InstanceType": "t3.medium",
      "EnableReplica": "true"
    }
  }
}
```

Or directory mode (`root_path`):

```json
{
  "format": "cfn",
  "root_path": "/workspace/cloudformation",
  "options": {
    "parameters": {
      "AWS::Region": "us-east-1"
    }
  }
}
```

#### Request Rules

- `format` MUST equal `"cfn"` (otherwise `FailedPrecondition` with `ErrorInfo{Reason: "UNSUPPORTED_FORMAT", Domain: "finfocus.v1.CostParseService"}`).
- Exactly one of `files` or `root_path` MUST be set (conflicting binary/JSON oneof members or missing input returns `InvalidArgument`).
- `files[].path` must be a unique portable relative path (no leading `/`, `\`, `:`, NUL, empty segments, `.`, or `..`).
- `root_path` scans `.yaml`, `.yml`, `.json`, and `.template` regular files within root containment (`os.OpenRoot`, escaping symlinks and non-regular files rejected). Files lacking CloudFormation markers (`AWSTemplateFormatVersion` or `Resources` map with typed entries) are ignored; all bytes read count against `parse_max_input_bytes`. A file that fails to parse or breaks an AST limit is ignored the same way unless its raw bytes contain `AWSTemplateFormatVersion` or `Resources`, so a JSON file with comments or a Helm chart does not fail the request while a broken template still does.
- `options` accepts only `"parameters"` (a map of scalar strings/numbers/booleans). Unknown option keys or malformed structures return `InvalidArgument`.
- `options.parameters["AWS::Region"]` MUST be non-empty whenever any emitted resource belongs to a billable regional AWS service; otherwise `InvalidArgument` is returned citing missing `AWS::Region`.

### Error Status Matrix

| Condition | gRPC / Connect Code | Details / Message |
| --- | --- | --- |
| Missing/conflicting input, unsafe/duplicate `files[].path`, unknown option key, malformed `parameters` | `InvalidArgument` | Identifies offending field, path, or option key |
| Unparseable YAML or JSON syntax, YAML anchor/depth limit exceeded | `InvalidArgument` | Identifies `<path>:<line>` when physical line is known |
| Escaping symlink, non-regular file (FIFO/device), unreadable root | `InvalidArgument` | Identifies `<path>` without leaking host filesystem paths outside root |
| Regional resources emitted without `options.parameters["AWS::Region"]` | `InvalidArgument` | States `AWS::Region` parameter is required for regional resources |
| Unadvertised `format` (not `"cfn"`) | `FailedPrecondition` | `ErrorInfo{Reason: "UNSUPPORTED_FORMAT", Domain: "finfocus.v1.CostParseService"}` |
| Cumulative raw bytes exceed `1048576` | `ResourceExhausted` | States `parse_max_input_bytes` limit exceeded |
| Unexpected response contract violation | `Internal` | Sanitized internal validation failure |

### Response (`pbc.ParseResponse`)

```json
{
  "resources": [
    {
      "resource": {
        "provider": "aws",
        "resource_type": "aws:ec2/instance:Instance",
        "sku": "t3.medium",
        "region": "us-east-1",
        "attributes": {
          "instanceType": "t3.medium",
          "rootBlockDevice": {
            "volumeType": "gp3",
            "volumeSize": 20
          }
        }
      },
      "source_id": "WebServer",
      "unknown_properties": ["tenancy"],
      "action": "PARSE_ACTION_UNSPECIFIED"
    }
  ],
  "warnings": [
    {
      "severity": "PARSE_WARNING_SEVERITY_WARNING",
      "code": "condition_unresolved",
      "message": "Condition \"IsProd\" could not be statically evaluated; resource included",
      "source_id": "WebServer"
    },
    {
      "severity": "PARSE_WARNING_SEVERITY_WARNING",
      "code": "resource_skipped",
      "message": "Unsupported CloudFormation resource type \"Custom::Widget\" skipped",
      "source_id": "CustomSetup"
    }
  ]
}
```

#### Response Invariants

- Single-file request: `source_id` is `<LogicalID>`.
- Multi-file request (> 1 CFN template file): `source_id` is `<path>:<LogicalID>`.
- Every path in `unknown_properties` is absent from `resource.attributes` (never `null`), dot-separated, unique, and sorted.
- Legitimate resolved `0`, `false`, and `""` values remain present in `resource.attributes`.
- `action` is unset (`PARSE_ACTION_UNSPECIFIED`).
- `expires_at` is unset.
- Repeated calls with identical input return `proto.Equal`-identical responses.
