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

## Restaurer la base MySQL

Les sauvegardes du CronJob `mysql-backup` sont visibles dans `/backup` depuis le pod MySQL.

```bash
kubectl -n aegis-flux exec mysql-0 -- ls -l /backup
# Restaurer la plus recente (remplace les tables existantes)
kubectl -n aegis-flux exec mysql-0 -- bash -c 'f=$(ls -1t /backup/*.sql.gz | head -1); gunzip -c "$f" | MYSQL_PWD=$MYSQL_PASSWORD mysql -h 127.0.0.1 -u "$MYSQL_USER" "$MYSQL_DATABASE"'
# Sauvegarder tout de suite, sans attendre 2 h du matin
kubectl -n aegis-flux create job --from=cronjob/mysql-backup backup-manuel
```

Limite : le volume de sauvegarde est sur le meme noeud que la base. Il protege d'une erreur, pas de la perte de la machine.
