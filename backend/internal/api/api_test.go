package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"safebase-backend/internal/database"
	"safebase-backend/internal/models"
	"safebase-backend/internal/scheduler"

	"github.com/gin-gonic/gin"
)

// setupRouter démarre l'API complète sur une base SQLite temporaire.
// Le test de connexion aux bases est remplacé par `conn` : pas besoin
// d'un vrai MySQL/PostgreSQL pour tester la logique des handlers.
func setupRouter(t *testing.T, conn func(models.Database) error) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dir := t.TempDir()
	if err := database.InitDB(filepath.Join(dir, "test.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}

	original := testConnection
	testConnection = conn
	t.Cleanup(func() { testConnection = original })

	sched := scheduler.NewScheduler(filepath.Join(dir, "backups"))
	return SetupRoutes(NewHandler(sched))
}

func doJSON(t *testing.T, r *gin.Engine, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// registerUser crée un compte et renvoie son token JWT.
func registerUser(t *testing.T, r *gin.Engine) string {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"name": "Test", "email": "test@example.test", "password": "motdepasse",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("register: attendu 201, reçu %d : %s", w.Code, w.Body.String())
	}
	var resp AuthResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Token == "" {
		t.Fatalf("register: token absent : %s", w.Body.String())
	}
	return resp.Token
}

var okConn = func(models.Database) error { return nil }

var sampleDB = map[string]any{
	"name": "prod", "type": "mysql", "host": "mysql", "port": 3306,
	"username": "testuser", "password": "testpass", "database": "testdb",
}

func TestHealth(t *testing.T) {
	r := setupRouter(t, okConn)
	w := doJSON(t, r, http.MethodGet, "/health", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("attendu 200, reçu %d", w.Code)
	}
}

func TestProtectedRoutesRequireToken(t *testing.T) {
	r := setupRouter(t, okConn)

	cases := map[string]string{
		"sans token":     "",
		"token invalide": "pas-un-jwt",
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			w := doJSON(t, r, http.MethodGet, "/api/databases", token, nil)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("attendu 401, reçu %d", w.Code)
			}
		})
	}
}

func TestRegisterThenLogin(t *testing.T) {
	r := setupRouter(t, okConn)
	registerUser(t, r)

	w := doJSON(t, r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "test@example.test", "password": "motdepasse",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("login: attendu 200, reçu %d : %s", w.Code, w.Body.String())
	}

	w = doJSON(t, r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"email": "test@example.test", "password": "mauvais",
	})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("mauvais mot de passe: attendu 401, reçu %d", w.Code)
	}
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	r := setupRouter(t, okConn)
	registerUser(t, r)

	w := doJSON(t, r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"name": "Autre", "email": "test@example.test", "password": "motdepasse",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("attendu 409, reçu %d", w.Code)
	}
}

func TestCreateDatabaseSavesReachableDatabase(t *testing.T) {
	r := setupRouter(t, okConn)
	token := registerUser(t, r)

	w := doJSON(t, r, http.MethodPost, "/api/databases", token, sampleDB)
	if w.Code != http.StatusCreated {
		t.Fatalf("attendu 201, reçu %d : %s", w.Code, w.Body.String())
	}
	var created models.Database
	json.Unmarshal(w.Body.Bytes(), &created)
	if created.ID == "" || created.Status != "connected" {
		t.Fatalf("base mal créée : %+v", created)
	}

	var count int64
	database.DB.Model(&models.Database{}).Count(&count)
	if count != 1 {
		t.Fatalf("attendu 1 base enregistrée, reçu %d", count)
	}
}

// Régression : une base injoignable (ex. mauvais port) était enregistrée
// avec le statut « connected » et l'erreur n'apparaissait qu'à la sauvegarde.
func TestCreateDatabaseRejectsUnreachableDatabase(t *testing.T) {
	r := setupRouter(t, func(models.Database) error {
		return errors.New("aucun serveur ne répond sur mysql:3307")
	})
	token := registerUser(t, r)

	w := doJSON(t, r, http.MethodPost, "/api/databases", token, sampleDB)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("attendu 400, reçu %d : %s", w.Code, w.Body.String())
	}
	var body map[string]string
	json.Unmarshal(w.Body.Bytes(), &body)
	if body["error"] != "Connexion impossible : aucun serveur ne répond sur mysql:3307" {
		t.Fatalf("message d'erreur inattendu : %q", body["error"])
	}

	var count int64
	database.DB.Model(&models.Database{}).Count(&count)
	if count != 0 {
		t.Fatalf("aucune base ne doit être enregistrée, reçu %d", count)
	}
}

func TestUpdateDatabaseRetestsConnection(t *testing.T) {
	reachable := true
	r := setupRouter(t, func(models.Database) error {
		if !reachable {
			return errors.New("injoignable")
		}
		return nil
	})
	token := registerUser(t, r)

	w := doJSON(t, r, http.MethodPost, "/api/databases", token, sampleDB)
	var created models.Database
	json.Unmarshal(w.Body.Bytes(), &created)

	reachable = false
	update := map[string]any{}
	for k, v := range sampleDB {
		update[k] = v
	}
	update["port"] = 3307
	w = doJSON(t, r, http.MethodPut, "/api/databases/"+created.ID, token, update)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("attendu 400, reçu %d", w.Code)
	}

	var stored models.Database
	database.DB.First(&stored, "id = ?", created.ID)
	if stored.Port != 3306 {
		t.Fatalf("la modification refusée ne doit pas être enregistrée (port=%d)", stored.Port)
	}
}

func TestManualBackupUnknownDatabase(t *testing.T) {
	r := setupRouter(t, okConn)
	token := registerUser(t, r)

	w := doJSON(t, r, http.MethodPost, "/api/backups/manual", token, map[string]string{"databaseId": "inexistant"})
	if w.Code != http.StatusNotFound {
		t.Fatalf("attendu 404, reçu %d", w.Code)
	}
}

// Une sauvegarde qui échoue doit apparaître dans l'historique et passer
// la base en statut « error ». Le type de base invalide fait échouer la
// sauvegarde sans avoir besoin de réseau.
func TestManualBackupFailureIsRecorded(t *testing.T) {
	r := setupRouter(t, okConn)
	token := registerUser(t, r)

	db := models.Database{ID: "db-1", Name: "cassée", Type: "oracle", Host: "x", Port: 1, Username: "u", Password: "p", Database: "d", Status: "connected"}
	database.DB.Create(&db)

	w := doJSON(t, r, http.MethodPost, "/api/backups/manual", token, map[string]string{"databaseId": "db-1"})
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("attendu 500, reçu %d", w.Code)
	}

	var backups []models.Backup
	database.DB.Find(&backups)
	if len(backups) != 1 || backups[0].Status != "failed" || backups[0].Type != "manual" {
		t.Fatalf("l'échec doit être enregistré dans l'historique : %+v", backups)
	}

	var stored models.Database
	database.DB.First(&stored, "id = ?", "db-1")
	if stored.Status != "error" {
		t.Fatalf("statut attendu « error », reçu %q", stored.Status)
	}
}
