# Implementation Plan: AWS support lifecycle pricing

**Spec**: [Feature specification](spec.md)

## Design

Embed a reviewed snapshot of AWS major-version dates as CSV. Parse it once
and match version components, keeping the caller's provider version in
the response. Build ordered `SupportPhaseWindow` values and use the SDK's
phase lookup for UTC boundaries. Published standard-support ends and
extended billing starts are distinct when AWS grants a grace period.

Reuse the existing RDS, EKS, and ElastiCache cost estimators and the
embedded Price List. Resolve calendar-selected support fees alongside
the explicit pricing inputs. EKS extended support adds a published
surcharge to the standard control-plane rate. For a versioned provisioned Aurora resource,
use the Aurora engine's rate and vCPU count. Shared cluster storage,
I/O, and serverless capacity are outside the provisioned instance estimate.
A cluster with no usable instance class still reports its known dates.

Send versioned estimates through the projected-cost path so alias rules,
cost arithmetic, and lifecycle fields agree. Keep unversioned estimates
on their existing path. Dates are independent of the price data and
require no runtime network calls or credentials.

## Verification

Check the snapshot against AWS's published calendars and run the
focused regression tests, `make test`, `make lint`, Markdown lint,
and Vale. Confirm the coverage includes the grace period, both extended
rate bands, and missing rates.
