#!/usr/bin/env bash
# Envoie le résultat de la pipeline CI/CD sur Google Chat.
#
# Appelé par le job « notify » de .github/workflows/ci-cd.yml, qui fournit
# les variables ci-dessous. En cas d'échec, le script interroge l'API GitHub
# pour retrouver le job et l'étape qui ont échoué, ainsi que les lignes
# d'erreur de leurs logs, et les ajoute au message.
#
# Variables attendues :
#   GOOGLE_CHAT_WEBHOOK  URL du webhook (secret GitHub)
#   GH_TOKEN             token GitHub (lecture des jobs et des logs)
#   REPO RUN_ID RUN_URL  dépôt, id et URL de l'exécution
#   REF_TYPE REF_NAME    « branch » / « tag » et son nom
#   SHA ACTOR            commit et auteur du push
#   COMMIT_MESSAGE       message du commit
#   RESULT_TEST_FRONTEND RESULT_TEST_BACKEND RESULT_BUILD   résultats des jobs
#   IMAGE_TAGS           tags Docker poussés (un par ligne), peut être vide
#
# Mode test local : DRY_RUN=1 affiche le JSON sans l'envoyer.

set -euo pipefail

: "${REPO:?}" "${RUN_ID:?}" "${RUN_URL:?}" "${SHA:?}"

# ---------- 1. Statut global ----------
results=("${RESULT_TEST_FRONTEND:-skipped}" "${RESULT_TEST_BACKEND:-skipped}" "${RESULT_BUILD:-skipped}")
status="success"
for r in "${results[@]}"; do
  case "$r" in
    failure) status="failure" ;;
    cancelled) [ "$status" = "success" ] && status="cancelled" ;;
  esac
done

case "$status" in
  success)   icon="✅"; label="SUCCÈS";  color="#188038" ;;
  failure)   icon="❌"; label="ÉCHEC";   color="#d93025" ;;
  cancelled) icon="⚪"; label="ANNULÉE"; color="#5f6368" ;;
esac

if [ "${REF_TYPE:-branch}" = "tag" ]; then
  env_label="production"
else
  env_label="développement"
fi

short_sha="${SHA:0:7}"
commit_title="$(printf '%s' "${COMMIT_MESSAGE:-}" | head -n 1)"

job_icon() {
  case "$1" in
    success) echo "✅" ;; failure) echo "❌" ;; cancelled) echo "⚪" ;; *) echo "⏭️" ;;
  esac
}
jobs_summary="$(job_icon "${RESULT_TEST_FRONTEND:-skipped}") Tests frontend : ${RESULT_TEST_FRONTEND:-skipped}
$(job_icon "${RESULT_TEST_BACKEND:-skipped}") Tests backend : ${RESULT_TEST_BACKEND:-skipped}
$(job_icon "${RESULT_BUILD:-skipped}") Build &amp; push Docker : ${RESULT_BUILD:-skipped}"

# ---------- 2. Raison de l'échec (via l'API GitHub) ----------
failure_details=""
if [ "$status" = "failure" ] && [ -n "${GH_TOKEN:-}" ]; then
  # Jobs en échec + nom de l'étape en échec. Le run est encore « en cours »
  # (ce job tourne), mais les jobs précédents sont terminés et lisibles.
  failed_jobs="$(gh api "repos/${REPO}/actions/runs/${RUN_ID}/jobs?per_page=100" \
    --jq '.jobs[] | select(.conclusion == "failure")
          | "\(.id)\t\(.name)\t\([.steps[] | select(.conclusion == "failure") | .name] | join(", "))"' \
    2>/dev/null || true)"

  while IFS=$'\t' read -r job_id job_name failed_steps; do
    [ -z "${job_id:-}" ] && continue
    # Lignes d'erreur du log : annotations ##[error] et sorties typiques
    # des outils (tests Go, Vitest, ESLint, compilation TypeScript).
    errors="$(gh api "repos/${REPO}/actions/jobs/${job_id}/logs" 2>/dev/null \
      | sed -E 's/^[0-9T:.-]+Z //' \
      | grep -E '##\[error\]|--- FAIL|^FAIL|FAIL |✗|×|\.go:[0-9]+:|error TS[0-9]+|[0-9]+:[0-9]+ +error|AssertionError|Error:|panic:|npm ERR!' \
      | grep -v 'Process completed with exit code' \
      | sed -E 's/##\[error\]//' \
      | tail -n 12 || true)"
    [ -z "$errors" ] && errors="(pas de ligne d'erreur détectée : voir les logs complets)"
    failure_details+="<b>Job :</b> ${job_name}
<b>Étape :</b> ${failed_steps:-inconnue}
$(printf '%s' "$errors" | jq -Rrs @html)

"
  done <<< "$failed_jobs"
fi

# ---------- 3. Construction du message (jq échappe tout correctement) ----------
payload="$(jq -n \
  --arg icon "$icon" --arg label "$label" --arg color "$color" \
  --arg repo "$REPO" --arg ref "${REF_NAME:-}" --arg env "$env_label" \
  --arg sha "$short_sha" --arg sha_url "https://github.com/${REPO}/commit/${SHA}" \
  --arg author "${ACTOR:-}" --arg title "$commit_title" \
  --arg jobs "$jobs_summary" --arg run_url "$RUN_URL" \
  --arg images "${IMAGE_TAGS:-}" --arg details "$failure_details" \
  '
  def br: gsub("\n"; "<br>");
  {
    text: "\($icon) \($repo) CI/CD : \($label) (\($ref), commit \($sha))",
    cardsV2: [{
      cardId: "pipeline",
      card: {
        header: {
          title: "\($icon) Pipeline CI/CD : \($label)",
          subtitle: "\($repo) · \($ref) · \($env)"
        },
        sections: ([
          {
            header: "Commit",
            widgets: [
              { decoratedText: { topLabel: "Commit", text: "<a href=\"\($sha_url)\">\($sha)</a> par \($author | @html)" } },
              { decoratedText: { topLabel: "Message", text: ($title | @html), wrapText: true } }
            ]
          },
          {
            header: "Étapes",
            widgets: [ { textParagraph: { text: ($jobs | br) } } ]
          }
        ]
        + (if $details != "" then [{
            header: "<font color=\"\($color)\">Raison de l’échec</font>",
            widgets: [ { textParagraph: { text: ($details | br) } } ]
          }] else [] end)
        + (if $images != "" then [{
            header: "Images publiées sur GHCR",
            collapsible: true,
            uncollapsibleWidgetsCount: 0,
            widgets: [ { textParagraph: { text: ($images | @html | br) } } ]
          }] else [] end)
        + [{
            widgets: [{ buttonList: { buttons: [{
              text: "Voir les logs",
              onClick: { openLink: { url: $run_url } }
            }] } }]
          }])
      }
    }]
  }')"

if [ "${DRY_RUN:-0}" = "1" ]; then
  printf '%s\n' "$payload"
  exit 0
fi

if [ -z "${GOOGLE_CHAT_WEBHOOK:-}" ]; then
  echo "::error::Secret GOOGLE_CHAT_WEBHOOK absent : impossible d'envoyer la notification."
  exit 1
fi

# --fail-with-body : un webhook invalide fait échouer le job (et on voit pourquoi)
curl --silent --show-error --fail-with-body \
  -X POST "$GOOGLE_CHAT_WEBHOOK" \
  -H "Content-Type: application/json; charset=UTF-8" \
  -d "$payload" > /dev/null

echo "Notification Google Chat envoyée (${label})."
