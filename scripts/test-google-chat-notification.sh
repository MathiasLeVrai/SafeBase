#!/bin/bash
# Envoie un message de test sur un webhook Google Chat.
# Usage : ./scripts/test-google-chat-notification.sh <WEBHOOK_URL>

set -euo pipefail

if [ -z "${1:-}" ]; then
    echo "Usage: $0 <WEBHOOK_URL>"
    exit 1
fi

echo "📧 Envoi d'une notification de test..."

# --fail-with-body : un webhook invalide renvoie une erreur HTTP, on l'affiche
if curl --silent --show-error --fail-with-body -X POST "$1" \
    -H "Content-Type: application/json; charset=UTF-8" \
    -d '{"text": "✅ SafeBase : test du webhook CI/CD réussi"}' > /dev/null; then
    echo "✅ Notification envoyée avec succès"
else
    echo "❌ Erreur lors de l'envoi (URL du webhook invalide ?)"
    exit 1
fi
