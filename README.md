# SafeBase

Application web pour gérer et automatiser les sauvegardes de bases de données MySQL et PostgreSQL.

Stack : Go (backend) + React (frontend) + Docker

## Démarrage rapide

```bash
docker compose up -d
```

Accès : http://localhost:3000

## Architecture

```
SafeBase/
├── backend/          # API Go (port 8081)
│   ├── cmd/         # Point d'entrée
│   ├── internal/    # Code métier
│   │   ├── api/     # Routes et handlers
│   │   ├── backup/  # Logique de sauvegarde
│   │   ├── database/# Gestion DB
│   │   ├── models/  # Modèles de données
│   │   └── scheduler/# Planificateur cron
│   └── Dockerfile
├── src/             # Frontend React (port 3000)
│   ├── components/
│   ├── pages/
│   └── services/
└── docker-compose.yml
```

## Services Docker

- **frontend** : React + Nginx (port 3000)
- **backend** : API Go (port 8081)
- **mysql** : Base de test MySQL (port 3306)
- **postgresql** : Base de test PostgreSQL (port 5433)

## Commandes Docker

```bash
# Démarrer
docker compose up -d

# Arrêter
docker compose down

# Logs
docker compose logs -f
docker compose logs -f backend
docker compose logs -f frontend

# Rebuild après modif code
docker compose up -d --build

# Voir l'état
docker compose ps

# Supprimer tout (y compris données)
docker compose down -v
```

## Bases de données de test

Les credentials sont dans docker-compose.yml.

**MySQL :**

- Host: `mysql` (dans Docker) ou `localhost` (depuis la machine)
- Port: 3306
- User: testuser
- Password: testpass
- Database: testdb

**PostgreSQL :**

- Host: `postgresql` (dans Docker) ou `localhost` (depuis la machine)
- Port: 5432 (interne) / 5433 (externe)
- User: testuser
- Password: testpass
- Database: testdb

## Développement local (sans Docker)

### Backend

```bash
cd backend
go run cmd/server/main.go
```

Le backend démarre sur http://localhost:8081

### Frontend

```bash
npm install
npm run dev
```

Le frontend démarre sur http://localhost:3000 (même port que le frontend Docker : ne lance pas les deux en même temps).

## Fonctionnalités

- Connexion à des bases MySQL/PostgreSQL (locales ou distantes)
- Sauvegardes manuelles à la demande
- Planification automatique avec expressions cron
- Historique des sauvegardes
- Restauration de sauvegardes
- Dashboard avec statistiques
- Système d'alertes
- Authentification JWT

## CI/CD Pipeline

Fichier : [`.github/workflows/ci-cd.yml`](.github/workflows/ci-cd.yml)

```
push sur main ─┐                    ┌─► images DEV  :dev, :dev-<sha>
               ├─► tests ─► build ──┤
tag vX.Y.Z ────┘   (front + back)   └─► images PROD :X.Y.Z, :X.Y, :prod, :latest
                          │
                          └──────────► notification Google Chat (toujours)
```

### Étapes

| Job | Ce qu'il fait | Bloquant |
|---|---|---|
| **Tests frontend** | `npm ci` → ESLint (0 warning) → Vitest → build TypeScript/Vite | oui |
| **Tests backend** | `gofmt` → `go vet` → `go test -race` | oui |
| **Build & push** | Construit les images `frontend` et `backend` (en parallèle) et les pousse sur GHCR | lancé seulement si tous les tests passent |
| **Notification** | Carte Google Chat : statut, commit, auteur, statut de chaque job, images publiées et, en cas d'échec, le job, l'étape et les lignes d'erreur des logs | s'exécute toujours |

### Images Docker et environnements

| Déclencheur | Environnement | Tags |
|---|---|---|
| `git push` sur `main` | développement | `dev`, `dev-<sha>` |
| `git tag v1.2.0 && git push --tags` | production | `1.2.0`, `1.2`, `prod`, `latest` |

L'environnement est injecté dans l'image au build (`APP_ENV`, `APP_VERSION`) :

- `GET /health` renvoie `{"environment": "production", "version": "1.2.0", ...}` ;
- l'interface l'affiche sous le logo (`dev · dev-abc1234` ou `prod · 1.2.0`) ;
- en production, Gin passe en mode `release`.

```bash
docker pull ghcr.io/mathiaslevrai/safebase/backend:dev
docker pull ghcr.io/mathiaslevrai/safebase/frontend:prod
```

### Configuration initiale (une seule fois)

1. **Webhook Google Chat** : Google Chat → l'espace → *Applications et intégrations* → *Webhooks* → ajouter, puis copier l'URL.
2. **Secret GitHub** : *Settings → Secrets and variables → Actions → New repository secret*, nom `GOOGLE_CHAT_WEBHOOK`.
3. **Permissions** : *Settings → Actions → General → Workflow permissions* → *Read and write permissions*.

### Lancer les vérifications en local (les mêmes que la pipeline)

```bash
# Frontend
npm run lint && npm test && npm run build

# Backend
cd backend && gofmt -l . && go vet ./... && go test -race ./...

# Aperçu du message Google Chat, sans l'envoyer
DRY_RUN=1 REPO=MathiasLeVrai/SafeBase RUN_ID=0 RUN_URL=https://github.com SHA=$(git rev-parse HEAD) \
  RESULT_TEST_FRONTEND=success RESULT_TEST_BACKEND=success RESULT_BUILD=success \
  bash .github/scripts/notify-google-chat.sh | jq .

# Envoyer un message de test sur le webhook
./scripts/test-google-chat-notification.sh "URL_DU_WEBHOOK"
```

### Problèmes courants

- **La pipeline échoue** : la notification Google Chat indique le job, l'étape et les lignes d'erreur. Le bouton « Voir les logs » ouvre l'exécution sur GitHub.
- **Pas de notification** : vérifier le secret `GOOGLE_CHAT_WEBHOOK`. S'il manque ou est invalide, le job *Notification* échoue et l'explique.
- **`denied` lors du push Docker** : activer *Read and write permissions* (voir plus haut).
- **Images invisibles** : GitHub → *Packages* → le package → *Package settings* → *Change visibility* → *Public*.

## Variables d'environnement

Le backend utilise ces variables (définies dans docker-compose.yml) :

- `PORT` : Port du serveur (8081)
- `DB_PATH` : Chemin de la base SQLite interne
- `BACKUP_DIR` : Dossier des sauvegardes
- `JWT_SECRET` : Secret pour les tokens JWT
- `APP_ENV` : `development` ou `production` (injecté par la pipeline au build de l'image)
- `APP_VERSION` : version affichée par `/health` et dans l'interface (injectée par la pipeline)

## Volumes Docker

Les données persistantes sont dans des volumes :

- `backend_data` : Base SQLite interne
- `backend_backups` : Fichiers de sauvegarde
- `mysql_data` : Données MySQL de test
- `postgres_data` : Données PostgreSQL de test

Sauvegarder un volume :

```bash
docker run --rm \
  -v safebase_backend_data:/data \
  -v $(pwd)/backups:/backup \
  alpine tar czf /backup/backup_$(date +%Y%m%d).tar.gz -C /data .
```

## Notes

- Le frontend fait des appels API vers `/api` qui est proxyfié vers le backend par Nginx
- Les bases de test MySQL et PostgreSQL sont créées automatiquement au démarrage
- Le scheduler cron du backend vérifie les planifications toutes les minutes
- Les sauvegardes sont stockées dans le volume `backend_backups`
- L'authentification utilise JWT stocké dans localStorage

## Dépannage

**Le frontend ne charge pas :**

- Vérifier que le backend est démarré : `docker compose logs backend`
- Vérifier l'URL de l'API dans le code (devrait être `/api`)

**Impossible de se connecter à une base :**

SafeBase teste la connexion quand on ajoute ou modifie une base, et affiche la cause en cas d'échec (hôte introuvable, port fermé, accès refusé, base inexistante).

- Depuis l'interface, utiliser `mysql` (port `3306`) ou `postgresql` (port `5432`) comme host, pas `localhost`
- Pour une base installée sur ta machine (hors Docker), utiliser `host.docker.internal`
- Depuis la machine, utiliser `localhost` (MySQL `3306`, PostgreSQL `5433`)

**Les sauvegardes échouent :**

- Vérifier les credentials de la base
- Vérifier que mysqldump/pg_dump sont installés dans le container backend
- Voir les logs : `docker compose logs backend`

**Le container redémarre en boucle :**

- `docker compose logs [service]` pour voir l'erreur
- Souvent un problème de port déjà utilisé ou de healthcheck qui échoue

## Commandes utiles

```bash
# Entrer dans un container
docker exec -it safebase-backend sh
docker exec -it safebase-frontend sh

# Voir les stats (CPU, RAM)
docker stats

# Nettoyer Docker
docker system prune -a
docker volume prune
```
