## spofcheck report

spofcheck test · 7 resources · kubernetes

**3 findings (0 high, 3 medium, 0 low) · 1 check skipped**

Checked 5 of 7 resources. The other 2 are of a type no rule covers; `spofcheck inventory` lists them.

| Severity | Rule | Resource | What is wrong | Fix |
|---|---|---|---|---|
| MEDIUM | SPOF-K8S-001 | `kubernetes_deployment.worker` | Deployment runs a single pod (spec.replicas = 1) and no autoscaler in this Terraform project targets it. When the pod's node fails or is drained for an upgrade, the workload is down until a new pod is ready. | Run 2 or more replicas (replicas, or a horizontal pod autoscaler with min_replicas of 2 or more) and spread the pods over nodes and zones. If the application cannot run more than one copy, record that under ignore in .spofcheck.yaml |
| MEDIUM | SPOF-K8S-001 | `kubernetes_deployment_v1.web` | Deployment can be scaled in to a single pod by its autoscaler (spec.min_replicas = 1). When that pod's node fails or is drained for an upgrade, the workload is down until a new pod is ready. | Run 2 or more replicas (replicas, or a horizontal pod autoscaler with min_replicas of 2 or more) and spread the pods over nodes and zones. If the application cannot run more than one copy, record that under ignore in .spofcheck.yaml |
| MEDIUM | SPOF-K8S-001 | `kubernetes_stateful_set.queue` | StatefulSet runs a single pod (spec.replicas = 1) and no autoscaler in this Terraform project targets it. When the pod's node fails or is drained for an upgrade, the workload is down until a new pod is ready. | Run 2 or more replicas (replicas, or a horizontal pod autoscaler with min_replicas of 2 or more) and spread the pods over nodes and zones. If the application cannot run more than one copy, record that under ignore in .spofcheck.yaml |

### What was checked

| Rule | Check | Passed | Failed | Skipped |
|---|---|---|---|---|
| SPOF-K8S-001 | Workload runs a single replica | 1 | 3 | 1 |

### Resilience score

| Overall | Redundancy | Data protection | Change safety | Capacity |
|---|---|---|---|---|
| **25/100** | 25 | n/a | n/a | n/a |

### Skipped

Checks that could not be decided from this file.

| Rule | Resource | Reason |
|---|---|---|
| SPOF-K8S-001 | `kubernetes_deployment.reports` | spec.replicas is unknown until apply |

---
Need a deeper review? Cloudtech Engineering runs resilience reviews: https://cloudtech.engineering/spofcheck/
