# Runbook

Première réponse aux alertes définies dans `07-Monitoring/manifests/01-blackbox-probes.yaml`.

## Service down

1. `kubectl get pods -n aegis` puis `kubectl describe pod -n aegis <pod>`.
2. `kubectl logs -n aegis <pod>` et vérifier les endpoints : `kubectl get endpoints -n aegis`.
3. Si le problème suit un déploiement, revenir au commit précédent du manifeste : ArgoCD resynchronise.

## CrashLoopBackOff

1. `kubectl logs -n aegis <pod> --previous`.
2. Vérifier la configuration (`aegis-config`, `aegis-secret`) et les limites mémoire (`OOMKilled`).

## MySQL down

1. `kubectl get statefulset,pvc -n aegis`.
2. `kubectl logs -n aegis mysql-0` et vérifier l'espace disque du volume.
