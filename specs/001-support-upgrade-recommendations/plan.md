# Implementation plan

Use the estimators from #512 to get lifecycle windows at the same time
for every resource in a recommendations request. Keep resource type tokens
for Aurora so the estimator can use the right provisioned instance rate.
Normalize types for filters and service routing.

Select the relevant priced window and reuse the existing modify
recommendation builder. Include the standard support deadline and the
embedded AWS calendar source. A grace-period estimate uses the upcoming
paid rate. The recommended configuration names standard support without
promising a specific direct upgrade.

Expose the integer lookahead in days in both plugin modes. The router
passes the setting to its region children.
A value of zero limits advice to resources already in extended support.
An invalid setting falls back to 90 days. Keep rate arithmetic and the
calendar in their existing implementations.
