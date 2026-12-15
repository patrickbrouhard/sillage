# Consultation de la bibliothèque

L’interface Web consulte `GET /api/v1/library` avec sa session habituelle.
L’outil MCP [`list_videos`](mcp.md#list_videos) utilise le même service de
consultation et la permission `mcp:read`. Le parcours historique
`GET /api/v1/videos` conserve sa liste exhaustive et son filtre facultatif sur un seul tag.
La [recherche globale](search.md) conserve son propre index et ses règles de recherche.

## Requête REST et URL Web

| Paramètre | Valeurs | Valeur par défaut |
| --- | --- | --- |
| `tag_id` | Identifiant entier positif, répétable. Au plus 32 valeurs avant déduplication. | Tous les tags |
| `publisher_id` | Identifiant entier positif d’un compte de publication. | Tous les publishers |
| `has_media` | `true` ou `false` | Indifférent |
| `has_transcript` | `true` ou `false` | Indifférent |
| `has_note` | `true` ou `false` | Indifférent |
| `sort` | Voir les six valeurs ci-dessous. | `newest` |
| `page` | Entier de 1 à 375299968947541. | 1 |

Les identifiants REST sont des entiers décimaux positifs sur 64 bits. Une requête invalide
produit HTTP 400 et le code `bad_request`. La limite de la chaîne de paramètres est de
4 096 octets. L’API refuse les paramètres inconnus et les répétitions d’un paramètre
autre que `tag_id`. Un ID valide inconnu donne zéro résultat. L’interface Web conserve
les autres paramètres de navigation dans l’URL et transmet uniquement les paramètres de
consultation à l’API.

Les zéros initiaux sont acceptés par REST. Dans l’interface, les graphies décimales
équivalentes désignent un même filtre. Le retrait d’un tag supprime toutes ses
graphies. L’URL saisie et le nombre d’occurrences transmis servent toujours à la
validation REST. Le JSON encode les identifiants en nombres. Au-delà de la zone
d’entiers sûrs de JavaScript, l’URL conserve l’identifiant exact, tandis que le
navigateur ne peut pas rapprocher cet identifiant d’un nombre JSON susceptible
d’avoir été arrondi.

Une vidéo doit porter tous les tags sélectionnés via ses associations directes.
Un publisher correspond dès qu’une source de la vidéo lui est associée. Le titre,
la durée, le publisher affiché et la miniature de la carte proviennent de la
première source par ID croissant. Si le publisher filtré appartient à une autre
source, la carte l’indique à côté du libellé « Autre source ».

Les trois indicateurs sont indépendants. Média local signifie qu’au moins un
`MediaFile` est enregistré. Transcription signifie qu’au moins une source a une
acquisition enregistrée. Ces deux critères peuvent être satisfaits par des sources
différentes. Une note est non vide dès qu’un caractère de son Markdown brut
n’est pas un blanc Unicode. Une référence, une capture ou une citation seule est
un contenu. Les lectures ne vérifient aucun fichier, ne lisent aucun snapshot et
n’acquièrent aucun contenu distant. Le Markdown est lu pour évaluer son contenu,
sans réécriture ni retour du texte dans la réponse.

| Tri | Présentation | Départage à égalité |
| --- | --- | --- |
| `newest` | Ajout le plus récent | ID vidéo décroissant |
| `oldest` | Ajout le plus ancien | ID vidéo croissant |
| `title_asc` | Titre de A à Z | ID vidéo croissant |
| `title_desc` | Titre de Z à A | ID vidéo croissant |
| `duration_asc` | Durée croissante | ID vidéo croissant |
| `duration_desc` | Durée décroissante | ID vidéo croissant |

La date est celle d’ajout dans Sillage. Le tri de titre utilise une collation
Unicode indépendante de la locale de la machine, insensible à la casse, avec
accents significatifs et classement numérique naturel. Les représentations
canoniquement équivalentes se départagent par ID. Le titre de repli d’une source
absente ou d’un titre vide est « Vidéo sans titre ». Les durées inconnues arrivent
en dernier dans les deux sens et zéro constitue une durée connue.

## Réponse REST

```http
GET /api/v1/library?tag_id=7&tag_id=12&has_transcript=true&has_note=false&sort=duration_desc
```

```json
{
  "items": [{
    "id": 103,
    "created_at": "2026-10-10T12:00:00Z",
    "sources": [{
      "id": 115,
      "provider": "youtube",
      "title": "Transactions SQLite",
      "duration_ms": 125000,
      "thumbnail_url": null,
      "publisher": {"id": 42, "provider": "youtube", "external_id": "UCexample", "name": null}
    }],
    "tags": [{"id": 7, "name": "SQLite"}, {"id": 12, "name": "Linux"}],
    "has_media": false,
    "has_transcript": true,
    "has_note": false
  }],
  "page": 1,
  "page_size": 24,
  "total": 1,
  "has_more": false
}
```

La page contient toutes les sources et tous les tags directs de chaque vidéo
sélectionnée. `publisher: null` indique l’absence d’association. Un objet
publisher avec `name: null` identifie un compte dont le nom est inconnu.
Miniature et durée peuvent être nulles. La réponse exclut les descriptions,
chapitres, contenus de note et de transcription, personnes et détails des médias.
Le total compte les vidéos correspondantes avant pagination. Une page valide
au-delà des résultats retourne `items: []`, son numéro et le même total, avec
`has_more: false`. Chaque requête lit un instantané. Le contenu peut évoluer
entre deux demandes de page.

## Lecture SQLite

Le service `internal/library` normalise les critères et partage le port de
consultation entre les interfaces. SQLite compte d’abord les vidéos puis sélectionne
24 identifiants dans l’ordre demandé. La première source est recherchée pour les
tris par titre et durée. Des lectures groupées reconstituent ensuite les sources
et les tags, indépendamment les uns des autres. Une transaction différée en
lecture seule maintient le même instantané pour le total, la page, les indicateurs
et les associations.

La migration `0020_library_indexes.sql` crée deux index sur les données existantes.
L’index `videos(created_at, id)` couvre les tris par date dans les deux sens.
L’index `media_files(video_id)` couvre la présence d’un média, y compris sans
source d’origine. La collation et l’évaluation de la note sont calculées à la lecture
sans projection persistée. La collation, isolée de FTS5 et des clés de tags, utilise
des instances indépendantes sur les lectures concurrentes.

La migration `0021_publisher_video_index.sql` remplace l’index par compte par
`video_sources(publisher_id, video_id)`. Les recherches par compte utilisent son
préfixe et le prédicat d’existence de la bibliothèque sonde les deux colonnes.
Plusieurs sources peuvent partager ce couple. L’index par vidéo couvre toujours
le chargement des sources et la sélection de la première source.
