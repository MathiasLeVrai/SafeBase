package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"safebase-backend/internal/models"
)

// connectionTimeout borne le test de connexion : une base injoignable
// ne doit pas bloquer la requête HTTP pendant des minutes.
const connectionTimeout = 10 * time.Second

// ValidateDatabase vérifie les champs obligatoires avant toute tentative réseau.
func ValidateDatabase(db models.Database) error {
	switch db.Type {
	case "mysql", "postgresql":
	default:
		return fmt.Errorf("type de base non supporté : %q (attendu : mysql ou postgresql)", db.Type)
	}
	if strings.TrimSpace(db.Host) == "" {
		return errors.New("l'hôte est obligatoire")
	}
	if db.Port < 1 || db.Port > 65535 {
		return fmt.Errorf("port invalide : %d (doit être entre 1 et 65535)", db.Port)
	}
	if strings.TrimSpace(db.Username) == "" {
		return errors.New("l'utilisateur est obligatoire")
	}
	if strings.TrimSpace(db.Database) == "" {
		return errors.New("le nom de la base est obligatoire")
	}
	return nil
}

// normalizeHost remplace localhost par 127.0.0.1 pour forcer une connexion TCP.
func normalizeHost(host string) string {
	if host == "localhost" {
		return "127.0.0.1"
	}
	return host
}

// TestConnection se connecte réellement à la base et exécute « SELECT 1 ».
// Elle renvoie une erreur lisible si la base est injoignable ou refuse l'accès.
func TestConnection(db models.Database) error {
	if err := ValidateDatabase(db); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), connectionTimeout)
	defer cancel()

	var cmd *exec.Cmd
	host := normalizeHost(db.Host)
	port := fmt.Sprintf("%d", db.Port)

	if db.Type == "mysql" {
		cmd = exec.CommandContext(ctx, findCommand("mariadb", "mysql"),
			"-h", host, "-P", port, "-u", db.Username,
			"--protocol=TCP", "--connect-timeout=5",
			"-e", "SELECT 1", db.Database,
		)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+db.Password)
	} else {
		cmd = exec.CommandContext(ctx, findCommand("psql"),
			"-h", host, "-p", port, "-U", db.Username, "-d", db.Database,
			"-w", "-c", "SELECT 1",
		)
		cmd.Env = append(os.Environ(), "PGPASSWORD="+db.Password, "PGCONNECT_TIMEOUT=5")
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("impossible de joindre %s:%d : délai dépassé", db.Host, db.Port)
		}
		return errors.New(ExplainError(db, stderr.String()))
	}
	return nil
}

// ExplainError transforme la sortie brute de mysqldump / pg_dump / psql
// en un message compréhensible, en gardant le détail technique à la fin.
func ExplainError(db models.Database, stderr string) string {
	s := strings.ToLower(stderr)
	target := fmt.Sprintf("%s:%d", db.Host, db.Port)

	var hint string
	switch {
	case strings.Contains(s, "unknown server host"),
		strings.Contains(s, "could not translate host name"),
		strings.Contains(s, "name or service not known"):
		hint = fmt.Sprintf("hôte introuvable : %q. Dans Docker, utilise le nom du service (mysql, postgresql) ; pour une base sur ta machine, utilise host.docker.internal", db.Host)
	case strings.Contains(s, "can't connect"),
		strings.Contains(s, "connection refused"),
		strings.Contains(s, "could not connect"),
		strings.Contains(s, "no route to host"):
		hint = fmt.Sprintf("aucun serveur ne répond sur %s : vérifie l'hôte et le port", target)
	case strings.Contains(s, "access denied"),
		strings.Contains(s, "password authentication failed"):
		hint = fmt.Sprintf("accès refusé pour l'utilisateur %q : vérifie l'utilisateur et le mot de passe", db.Username)
	case strings.Contains(s, "unknown database"),
		strings.Contains(s, "does not exist"):
		hint = fmt.Sprintf("la base %q n'existe pas sur %s", db.Database, target)
	default:
		hint = "échec de connexion à la base"
	}

	detail := lastMeaningfulLine(stderr)
	if detail == "" {
		return hint
	}
	return hint + " (" + detail + ")"
}

// lastMeaningfulLine garde la dernière ligne d'erreur utile, en ignorant
// les avertissements du client MariaDB qui n'expliquent pas l'échec.
func lastMeaningfulLine(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		low := strings.ToLower(l)
		if l == "" || strings.Contains(low, "deprecated program name") || strings.HasPrefix(low, "warning:") {
			continue
		}
		return l
	}
	return ""
}
