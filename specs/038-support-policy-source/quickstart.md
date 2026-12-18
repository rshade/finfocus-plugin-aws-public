# Quickstart: Extended-Support Policy Source

```bash
export FINFOCUS_PLUGIN_AWS_PUBLIC_SUPPORT_POLICY=advisory
export FINFOCUS_PLUGIN_WEB_ENABLED=true
./finfocus-plugin-aws-public   # router; prints PORT=<port>

curl -s -X POST "http://127.0.0.1:$PORT/finfocus.v1.PolicySourceService/EvaluatePolicies" \
  -H 'Content-Type: application/json' \
  -d '{"resources":[{"provider":"aws","resourceType":"aws:rds/instance:Instance",
       "tags":{"engine":"postgres","engineVersion":"11.22"}}]}'
```

Expected: one result with `aws-extended-support` = `POLICY_OUTCOME_FAIL`,
severity `POLICY_SEVERITY_ADVISORY`.

Verify off: unset the variable and restart; `GetPluginInfo` lists no
`PLUGIN_CAPABILITY_POLICY_SOURCE` and the procedure is not served (HTTP 404
over Connect, `Unimplemented` over gRPC).

Tests:

```bash
go test ./internal/pluginsettings/... ./internal/plugin/... ./internal/router/... -run 'Policy|Settings'
```
