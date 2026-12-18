# Data Model: Extended-Support Policy Source

All types are finfocus-spec v0.8.3 proto messages; this feature adds no
new wire types.

## Setting

| Value | Severity on FAIL | Served |
| --- | --- | --- |
| unset, `off` | — | No |
| `advisory` | `POLICY_SEVERITY_ADVISORY` | Yes |
| `mandatory` | `POLICY_SEVERITY_MANDATORY` | Yes |
| anything else | — | Startup fails |

## Covered resource families

| Service (after normalization) | Calendar product | Engine source |
| --- | --- | --- |
| `rds` (instance, cluster, cluster instance) | `rds-mysql`, `rds-postgresql`, `aurora-mysql`, `aurora-postgresql` | `engine` |
| `elasticache` (cluster, replication group) | `elasticache-redis` | `engine` (`redis`) |
| `eks` (cluster) | `eks` | none |

Version source: `engine_version` after alias resolution (`engineVersion`,
or `version` for EKS).

## Outcome function

Inputs: descriptor, evaluation time `at`, horizon days `h`, severity.

1. Not a covered family, or a foreign provider: NOT_APPLICABLE.
2. Engine absent or unrecognized (RDS, ElastiCache): no result.
3. Engine recognized without a calendar product: NOT_APPLICABLE.
4. No calendar quote for the version: no result.
5. Phase extended or end of life: FAIL.
6. Phase standard and standard end on or before `at + h`: FAIL.
7. Otherwise: PASS.

Severity is set only on FAIL. `rule_id` is always `aws-extended-support`.
