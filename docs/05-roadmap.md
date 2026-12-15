# Roadmap — Sillage

## Objectif actuel

**Préparer la première distribution publique de Sillage.** Une personne extérieure au
projet doit pouvoir installer Sillage, organiser ses vidéos, retrouver des passages
et réutiliser ses connaissances de façon autonome.

La [vision produit](00-project-brief.md) guide ces choix. Les [parcours actuels](01-product-and-ux.md)
décrivent les fonctions disponibles. Les [questions ouvertes](06-open-questions.md)
rassemblent les modalités qui restent à définir.

## Socle réalisé

Le **MVP technique** et le **MVP produit** sont atteints. La chaîne d’import YouTube,
de persistance SQLite et d’accès REST s’accompagne d’un espace de travail Web complet.

| Domaine | Capacités disponibles |
| --- | --- |
| Bibliothèque | Ajout par URL, détection des doublons, filtre par tag, catalogue de tags, publishers et personnes via REST |
| Espace de travail | Lecteurs YouTube et local, reprise par source, note Markdown avec sauvegarde automatique et contrôle de révision, références temporelles interactives |
| Transcription V1 | Acquisition explicite, consultation locale, recherche dans la transcription ouverte et citation |
| Chapitres V1 | Acquisition et actualisation par source, sommaire, navigation et insertion dans la note |
| Médias et données | Téléchargement volontaire, captures PNG, catalogue d’images, réinsertion et suppression définitive d’une vidéo |
| Recherche globale V1 | [Recherche FTS5](search.md) dans les métadonnées, tags directs et notes, résultats paginés, tris et extraits |
| Agents externes | [Consultation et enrichissement via MCP](mcp.md), [gestion des clés et permissions](api-keys.md) |
| Auto-hébergement | Construction Docker locale, journalisation structurée, propriétaire unique, authentification locale et OIDC, provisionnement déclaratif |

Les validations en conditions réelles restent suivies dans les recettes du
[lecteur](07-local-playback-validation.md), des [clients MCP](../tests/mcp/README.md)
et d’[Authelia](../tests/manual/oidc/README.md).

## Prochains jalons

L’ordre ci-dessous indique les priorités de développement. Dès la conception de chaque
évolution, examiner les usages par des agents IA externes, les contrats MCP existants
et les permissions nécessaires. L’intérêt d’exposer une nouvelle opération s’évalue au cas par cas.

### 1. Bibliothèque V2

Faciliter le classement et la navigation dans une bibliothèque grandissante. Améliorer
les filtres et les tris en exploitant en priorité les données et entités existantes.
[Arbitrages de bibliothèque](06-open-questions.md#11-bibliothèque-v2)

### 2. Recherche globale V2

Étendre la recherche aux transcriptions conservées. Permettre d’identifier un passage
pertinent et de le rejoindre dans la bonne source à la position correspondante.
[Arbitrages de recherche](06-open-questions.md#12-recherche-globale-v2)

### 3. Chapitres V2

Permettre de créer et modifier manuellement le découpage d’une vidéo, y compris
en l’absence de chapitres fournis. Étudier l’écriture via MCP dès la conception.
Elle pourra être incluse dans la même tranche si l’implémentation s’y prête.
[Arbitrages de chapitrage](06-open-questions.md#13-chapitres-v2)

### 4. Portabilité

Exporter les connaissances pour les réutiliser hors de Sillage. Privilégier Markdown
et valider le résultat dans Obsidian sans imposer de dépendance à cet éditeur.
[Arbitrages d’export](06-open-questions.md#14-portabilité)

### 5. Transcription V2

Améliorer la segmentation et la présentation des transcriptions pour faciliter la
lecture. Étudier notamment le découpage observable sur YouTube avant de choisir une méthode.
[Arbitrages de présentation](06-open-questions.md#15-transcription-v2)

### 6. Première distribution publique

Publier le code source sous licence open source et proposer une image Docker prête
à l’emploi. Privilégier une version `0.x`. Le numéro, les critères précis de publication
et les modalités de diffusion restent à définir.
[Arbitrages de distribution](06-open-questions.md#16-première-distribution-publique)

## Évolutions futures non planifiées

Les [pistes futures](06-open-questions.md#3-pistes-futures-non-planifiées) incluent
notamment les autres sources, les annotations structurées, les collections, les clips,
la reconnaissance vocale, les imports, la sauvegarde avancée, le desktop et les évolutions
d’administration et de déploiement homelab. Elles n’ont pas d’ordre de priorité arrêté.

## IA intégrée — report indéfini

Le développement de fonctions d’IA intégrées à Sillage est reporté indéfiniment.
Les [réflexions utiles](06-open-questions.md#4-ia-intégrée) sont conservées.
La consultation et l’enrichissement par des agents IA externes via MCP restent
une orientation forte du produit.

## Maintenance

À chaque jalon, actualiser le socle et les priorités, reporter les décisions validées
dans les spécifications concernées et retirer les questions résolues. Conserver les
recettes dans les documents de validation et l’historique ordinaire dans Git.
