# 0002 · Track runtime resources separately from retained state

The approved retirement contract in #26 preserves persistent data and removes
the Agent's runtime resources. Kubernetes foreground deletion of the Agent can
also collect independently managed data with an Agent owner reference.
Orphan propagation preserves that data but removes the Agent reference from
runtime resources as well.

The Agent stays the controller owner of its ServiceAccount, NetworkPolicy,
Deployment and Service. The latter three also have a non-controller owner
reference to the exact runtime ServiceAccount. The controller records the
account UID in Agent status after reconciling the references. This adds no
RBAC grant to the workload. It allows a retirement operation to identify its
runtime resources after orphaning the Agent. Storage and checkpoint writers
own their data separately.

A controller upgrade reconciles the additional references in place on
existing Agent-owned resources. The account UID in status is absent until
that reconciliation succeeds. A retirement client must observe the current
generation and this UID before relying on the new ownership relationship.
The controller continues to reject same-name resources with a foreign
controller owner. A rollback to a controller that only writes the Agent owner
reference requires disabling retirement operations that depend on the
additional reference.
