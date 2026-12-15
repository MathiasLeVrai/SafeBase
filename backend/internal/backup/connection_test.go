package backup

import (
	"strings"
	"testing"

	"safebase-backend/internal/models"
)

func validDB() models.Database {
	return models.Database{
		Name: "test", Type: "mysql", Host: "mysql", Port: 3306,
		Username: "testuser", Password: "testpass", Database: "testdb",
	}
}

func TestValidateDatabase(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*models.Database)
		wantErr string
	}{
		{"base valide", func(d *models.Database) {}, ""},
		{"postgresql valide", func(d *models.Database) { d.Type = "postgresql"; d.Port = 5432 }, ""},
		{"type inconnu", func(d *models.Database) { d.Type = "oracle" }, "type de base non supporté"},
		{"hôte vide", func(d *models.Database) { d.Host = "  " }, "hôte est obligatoire"},
		{"port zéro", func(d *models.Database) { d.Port = 0 }, "port invalide"},
		{"port trop grand", func(d *models.Database) { d.Port = 70000 }, "port invalide"},
		{"utilisateur vide", func(d *models.Database) { d.Username = "" }, "utilisateur est obligatoire"},
		{"nom de base vide", func(d *models.Database) { d.Database = "" }, "nom de la base est obligatoire"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := validDB()
			tt.mutate(&db)
			err := ValidateDatabase(db)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("aucune erreur attendue, reçu : %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("erreur attendue contenant %q, reçu : %v", tt.wantErr, err)
			}
		})
	}
}

// Les sorties stderr ci-dessous sont celles réellement produites par
// mariadb-dump / psql dans le conteneur backend.
func TestExplainError(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   []string
	}{
		{
			name: "mauvais port (le bug de base_dev)",
			stderr: "/usr/bin/mysqldump: Deprecated program name. It will be removed in a future release, use '/usr/bin/mariadb-dump' instead\n" +
				"WARNING: option --ssl-verify-server-cert is disabled, because of an insecure passwordless login.\n" +
				"mysqldump: Got error: 2002: \"Can't connect to server on 'mysql' (115)\" when trying to connect\n",
			want: []string{"aucun serveur ne répond sur mysql:3306", "Can't connect to server"},
		},
		{
			name:   "mauvais mot de passe MySQL",
			stderr: "ERROR 1045 (28000): Access denied for user 'testuser'@'172.18.0.4' (using password: YES)",
			want:   []string{"accès refusé pour l'utilisateur \"testuser\""},
		},
		{
			name:   "mauvais mot de passe PostgreSQL",
			stderr: "psql: error: connection to server at \"postgresql\" (172.18.0.3), port 5432 failed: FATAL:  password authentication failed for user \"testuser\"",
			want:   []string{"accès refusé"},
		},
		{
			name:   "base inexistante",
			stderr: "ERROR 1049 (42000): Unknown database 'testdb'",
			want:   []string{"la base \"testdb\" n'existe pas"},
		},
		{
			name:   "hôte inconnu",
			stderr: "psql: error: could not translate host name \"nexistepas\" to address: Name does not resolve",
			want:   []string{"hôte introuvable", "host.docker.internal"},
		},
		{
			name:   "erreur inconnue",
			stderr: "quelque chose d'inattendu",
			want:   []string{"échec de connexion", "quelque chose d'inattendu"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExplainError(validDB(), tt.stderr)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("message %q ne contient pas %q", got, w)
				}
			}
			if strings.Contains(got, "Deprecated program name") {
				t.Errorf("l'avertissement de dépréciation ne doit pas masquer l'erreur : %q", got)
			}
		})
	}
}

func TestNormalizeHost(t *testing.T) {
	if got := normalizeHost("localhost"); got != "127.0.0.1" {
		t.Errorf("localhost doit devenir 127.0.0.1, reçu %q", got)
	}
	if got := normalizeHost("mysql"); got != "mysql" {
		t.Errorf("un nom de service ne doit pas changer, reçu %q", got)
	}
}

func TestTestConnectionRejectsInvalidInputWithoutNetwork(t *testing.T) {
	db := validDB()
	db.Port = 0
	err := TestConnection(db)
	if err == nil || !strings.Contains(err.Error(), "port invalide") {
		t.Fatalf("la validation doit échouer avant toute connexion, reçu : %v", err)
	}
}
