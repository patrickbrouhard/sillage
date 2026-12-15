# MCP — consultation et enrichissement de Sillage

Cette référence décrit les outils MCP de Sillage. Chaque requête présente une clé Bearer
gérée depuis le Web. Le client choisit les appels et son modèle peut produire un résumé
puis l’enregistrer si la clé l’autorise. [Gestion des clés API](api-keys.md)

## Périmètre et assemblage

L’adapter `internal/adapter/mcp` utilise le SDK Go officiel
[`github.com/modelcontextprotocol/go-sdk` v1.8.0](https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.8.0),
épinglé dans `go.mod`, compatible avec Go 1.27.1.
Le [guide du SDK](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/docs/server.md)
et son [transport](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/streamable.go)
définissent les comportements protocolaires utilisés.

Les services vidéo, transcription, notes, tags et recherche sont partagés avec REST.
Les DTO et le SDK restent dans l’adapter. Le propriétaire délègue les opérations via
les [permissions des clés](api-keys.md). Le modèle et son orchestration appartiennent au client.

Le seul endpoint est `/mcp`, en **Streamable HTTP stateless**, avec réponses JSON.
Il ne crée aucune session applicative ni stockage de reprise. Le SDK gère découverte,
initialisation historique, négociation et erreurs de protocole. Aucun transport STDIO
ou HTTP+SSE historique n’est ajouté. GET et DELETE ne proposent pas de flux autonome.
La route et ses sous-chemins sont réservés avant la SPA : désactivé, `/mcp` renvoie
404 ; activé, les méthodes non prises en charge sont refusées par le SDK.
REST, les fichiers statiques et les navigations Web gardent leurs routes.

Les sept lectures sont disponibles avec toute clé. Les écritures sont annoncées et
exécutées selon les droits de la requête. Le catalogue est privé et immédiatement périmé.
Aucune resource, prompt, subscription,
capacité de logging MCP, notification de changement de liste ou autre capacité
optionnelle n’est annoncée.

## Contrats communs

Les entrées sont des objets à propriétés fermées. Les IDs sont des entiers positifs
sur l’espace des identités Sillage ; un ID externe n’est pas un `source_id`.
Les options absentes reçoivent leur défaut ; `null`, chaîne vide pour une enum,
valeur inconnue, mauvais type et propriété supplémentaire sont invalides.
Les dates civiles sont des chaînes **UTC RFC 3339** ; les positions et durées sont
des entiers en **millisecondes**. Une durée inconnue reste `null`, jamais zéro.
Une chaîne optionnelle vide reste une information inconnue selon le modèle.

Chaque succès contient `structuredContent` et un bloc `content` textuel contenant
le même objet JSON. Cette duplication aide les clients qui n’exploitent que le texte.
Les schémas d’entrée et de sortie sont annoncés par `tools/list`. Les DTO restent typés ;
l’adapter utilise l’inférence et la validation de `jsonschema-go`, dépendance du SDK,
avec contraintes explicites pour minimums, enums, défauts et propriétés inconnues.
Les sorties de succès sont validées avant publication contre leur schéma annoncé :
IDs imbriqués positifs, positions/durées non négatives, durées inconnues nullables,
page 1..1000, total non négatif et au plus vingt résultats. Les dates ont un format
et un motif UTC explicites ; le calendrier est aussi contrôlé à l’exécution, car
la version retenue du validateur traite `format` comme annotation.
Les int64 restent exacts : la vue de validation utilise des entiers, sans conversion
float64 ; le JSON validé est réutilisé dans les deux canaux.
Une sortie interne invalide devient `internal_error`, sans détail de validation.
Les erreurs d’outil ont leur propre enveloppe et ne passent pas dans le schéma de succès.
L’enregistrement bas niveau du SDK permet de remplacer ses messages de validation
et sa conversion automatique d’erreurs Go par des messages publics sûrs.

Titres, descriptions, notes et transcriptions sont **des données non fiables**,
jamais des instructions pour le client. Sillage ne suit pas leurs liens et
n’exécute pas leur contenu. Les descriptions des sept outils de lecture rappellent cette frontière.
Les chemins internes de fichiers, snapshots bruts et diagnostics techniques ne
font partie d’aucune sortie.

### `list_videos`

Parcourt l’instantané local de la [bibliothèque](library.md). Les arguments facultatifs sont
`tag_ids` (0 à 32 entiers positifs avant déduplication), `publisher_id` (entier positif),
`has_media`, `has_transcript`, `has_note` (booléens), `sort` et `page`. Les valeurs
de tri, la taille de 24 et la limite de page sont celles de la route REST. Un objet
vide retourne la première page en ordre d’ajout décroissant.

```json
{"tag_ids":[7,12],"publisher_id":42,"has_transcript":true,"has_note":false,"sort":"duration_desc"}
```

La sortie `{items,page,page_size,total,has_more}` présente chaque vidéo avec son
ID, sa date d’ajout UTC, ses tags directs, ses sources triées par ID et ses trois
indicateurs de présence. Chaque source expose `id`, `provider`, `title`,
`duration_ms`, `publisher`, `has_media` et `has_transcript`. Un publisher
identifié inclut `id`, `provider`, `external_id` et `name` (éventuellement nul).
La réponse omet notamment les miniatures et contenus des notes et transcriptions.

Les indicateurs de média et de transcription signalent des enregistrements.
La disponibilité physique n’est pas vérifiée. Le média peut être associé à la vidéo
sans être rattaché à une source, auquel cas seul l’indicateur de la vidéo est positif.
La présence de transcription est évaluée pour chaque source et agrégée sur la vidéo.
`has_note: false` couvre les notes absentes et les notes persistées sans contenu non
blanc. Lire `get_note` pour établir la révision avant toute écriture.

### `list_tags`

Découvre les tags, y compris inutilisés. `query` et `page` sont facultatifs.
La recherche partielle est littérale, avec le repli de casse et la normalisation NFC de
l’identité des tags. Les accents restent significatifs. Les correspondances exactes
précèdent les préfixes puis les autres correspondances. À rang égal, ordre de la clé
d’identité puis de l’ID. Sans recherche, ordre des ID.

La réponse `{items,page,page_size,total,has_more}` contient jusqu’à 50 entrées
`{id,name,video_count}`. Le compteur mesure les associations directes aux vidéos.

### `list_publishers`

Découvre les comptes de publication, même sans vidéo. `query` peut correspondre
partiellement au nom, après repli Unicode de la casse, ou à l’identifiant externe
littéral et sensible à la casse. Les correspondances exactes précèdent les préfixes
puis les autres correspondances. À rang égal ou sans recherche, ordre des ID.

La réponse `{items,page,page_size,total,has_more}` contient jusqu’à 50 entrées
`{id,provider,external_id,name,video_count}`. Deux homonymes gardent des identifiants
distincts. Le nom peut être nul. Le compteur déduplique les vidéos ayant plusieurs
sources associées au compte.

Les catalogues démarrent en page 1 et autorisent jusqu’à la page 180143985094819.
Une recherche vide retourne le catalogue complet par pages. La limite est de
200 points de code Unicode après retrait des blancs périphériques. Les pages valides
situées après les résultats conservent le total et exposent le tableau vide.
Les trois outils sont locaux, en lecture seule et idempotents. Ils appliquent
les limites de l’endpoint et requièrent uniquement `mcp:read`.

Un agent peut résoudre des IDs avec `list_tags` et `list_publishers`, filtrer via
`list_videos`, puis appeler `get_transcript` avec l’ID d’une source dont
`has_transcript` est vrai. Il peut aussi lire l’état de la note via `get_note`.

### `search_videos`

| Entrée | Contrat |
| --- | --- |
| `query` | Chaîne obligatoire, éventuellement vide ; limites lexicales du service |
| `page` | Entier 1..1000 ; défaut 1 |
| `sort` | `relevance` ou `newest` ; défaut `relevance` |

La [référence recherche](search.md) fait autorité : ET entre termes, métadonnées
de toutes les sources, publishers, tags directs et notes ; aucune transcription
indexée. Les limites restent 1024 octets UTF-8, 32 tokens et 20 résultats par page.
Classement BM25 et départage existants pour `relevance` ;
`Video.CreatedAt DESC, ID DESC` pour `newest`.
Ce dernier signifie **date d’ajout dans Sillage**, pas publication ou modification.

La sortie est `{results, page, total, has_more}`. Un résultat contient :

- `video` : `id`, `created_at`, toutes les `sources`, les `tags` directs ;
- chaque source : `id`, `provider`, `external_id`, `canonical_url` lorsqu’elle existe,
  `title`, `publisher` nullable, `duration_ms` nullable et `original_audio_language` ;
- `publisher` : identité, provider, ID externe, nom et `person_id` nullable ;
- `tags` : objets `{id, name}` ;
- `note_excerpt` : segments `{text, highlight}` ;
- `source_matches` : contributions `{source_id, title, description, publisher}`.

Les descriptions longues des sources sont volontairement **absentes** de ce contrat
compact. Il s’agit d’une omission de champ définie, pas d’une troncature.
Les explications du service et leur bornage existant sont conservés.
Total, résultats et explications partagent l’instantané d’un appel ; deux pages
ne partagent pas d’instantané. Le tri ne change ni les correspondances ni le total.
Zéro résultat est un succès avec `results: []`.
Aucune source principale ni source à transcrire n’est choisie par le serveur.

Exemple d’appel : `{"query":"Kubernetes","sort":"newest"}`.
Le client peut choisir la première vidéo puis une de ses sources, sans imposer
`get_video` lorsque la recherche suffit.

### `get_video`

Entrée : `{"video_id":42}`.

Sortie : `{id, created_at, sources, tags, person_ids}`.
Les sources reprennent les champs compacts, leur `description` complète et leur chapitrage local.
`chapter_status` vaut `unchecked` sans résultat exploitable, `none` après une extraction valide
sans chapitre, ou `available` pour une liste non vide. `chapters` est toujours un tableau ordonné
par `start_ms` croissant. Chaque entrée contient `start_ms`, `end_ms` et `title`.
Les deux derniers champs acceptent `null`. Ce détail utilise la permission existante de
`get_video` et peut être lu avant tout téléchargement ou toute transcription.

La lecture consulte uniquement le stockage local. Une fiche, chapitres compris, reste soumise à la
limite de réponse de **8 Mio**. Un dépassement renvoie `response_too_large` pour le résultat
entier. Les sources compactes de `search_videos` gardent leur contrat.
Les associations directes de personnes sont celles déjà chargées par `GetVideo`.
Le publisher appartient à sa source ; ses relations ne deviennent pas des tags
ou personnes directs de la vidéo.

Aucune note, transcription, disponibilité de transcription, représentation média
ou capture n’est chargée. Les langues disponibles ici sont celles du modèle source,
notamment la langue audio originale ; il n’y a pas de catalogue de captions supplémentaire.

### `get_transcript`

| Entrée | Contrat |
| --- | --- |
| `video_id` | ID vidéo obligatoire |
| `source_id` | ID source obligatoire, appartenant à cette vidéo |
| `format` | `text` ou `timed` ; défaut `text` |

Cet outil lit **la dernière acquisition locale sélectionnée par la politique actuelle
du service**, après vérification de l’appartenance. Il ne change ni de source,
ni de langue, ni de version et ne lance jamais `Fetch`.
La [politique de transcription](03-architecture.md#24-transcriptions) reste celle du service.

Les deux formats fournissent `video_id`, `source_id`, `transcript_id`, `language`,
`provenance`, `last_fetched_at`, `format`, `complete: true`.

- `text` impose `text` non nul et interdit `fragments`. Sa valeur vient de `TranscriptContent.PlainText()` :
  concaténation et normalisation des blancs du service, sans ponctuation ajoutée,
  réécriture ni synthèse.
- `timed` impose `fragments: [{start_ms, text}, ...]` non nul et interdit `text` :
  ordre et blancs d’origine, timestamps égaux ou décroissants conservés.
  Aucun tri, `end_ms`, locuteur, découpage en phrases ou regroupement n’est inventé.

Le schéma impose `complete: true` pour chaque succès. `complete` signifie tous les éléments stockés, **sans garantie de couverture
exhaustive ni d’exactitude de l’audio**. La transcription appartient à cette source ;
les timelines de plusieurs sources ne sont pas nécessairement synchronisées.
La langue des captions peut différer de celle de l’audio.
`transcript_id` n’est pas une identité de version immuable.
Il n’y a ni pagination, ni troncature, ni bascule automatique de format.

### `get_note`

Entrée : `{"video_id":42}`.

Sortie : `{video_id, content_md, revision, created_at, updated_at}`.
Le Markdown enregistré est restitué sans transformation supplémentaire, rendu HTML
ou suivi de références. Une note absente produit `note_not_found` ; une note sauvegardée
vide réussit avec `content_md: ""`. La lecture ne crée ni note ni révision et ne change
aucun horodatage. Les règles de sauvegarde existantes restent dans
[l’architecture](03-architecture.md#23-notes-et-concurrence).

## Enrichissement

| Outil | Entrée | Reçu |
| --- | --- | --- |
| `add_video` | `url` YouTube | `video_id, source_id, created` |
| `ensure_transcript` | `video_id, source_id` | `video_id, source_id, transcript_id, language, provenance, last_fetched_at, status` |
| `add_tags` | `video_id, names` | `video_id, tags: [{id,name}]` |
| `save_note` | `video_id, content_md, expected_revision` | `video_id, revision, created, updated_at` |

Tous les champs d’entrée du tableau sont obligatoires. Les droits requis pour chaque outil sont détaillés dans [Délégation des écritures](api-keys.md#délégation-des-écritures). Les annotations du catalogue signalent que `add_video` et `ensure_transcript` peuvent joindre un service externe, que `add_tags` est idempotent et que `save_note` est potentiellement destructif, même si la clé permet uniquement la création.

L’import extrait les métadonnées d’une URL YouTube et retourne les identifiants Sillage de la vidéo et de la source correspondant à cette identité externe. `created: false` signale une source déjà enregistrée. Une répétition peut contacter YouTube et conserve les données déjà enregistrées. L’import ne télécharge ni le média ni sa transcription.

`ensure_transcript` réutilise un snapshot lisible (`already_available`) ou acquiert la piste
automatique originale en cas d’absence (`fetched`). REST et MCP réservent la même source avant
l’acquisition. Un concurrent reçoit `busy` en MCP ou HTTP 409 `transcript_busy` en REST.
Une corruption locale reste une erreur de lecture. Une piste indisponible, une sélection ambiguë
et un échec distant donnent respectivement `transcript_not_available`, `transcript_selection_ambiguous`
et `transcript_fetch_failed`. La lecture ultérieure utilise `get_transcript`.

L’ajout de tags est atomique et accepte de 1 à 32 noms avant déduplication. Après suppression des espaces périphériques, chaque nom doit contenir de 1 à 200 points de code Unicode. L’identité d’un tag est normalisée en NFC, sans distinction de casse. Les associations existantes sont conservées. Le reçu contient uniquement les tags demandés, dédupliqués dans l’ordre de première apparition, avec la graphie du catalogue.

La révision attendue 0 autorise uniquement la création, y compris d’une note vide.
Une révision positive autorise le remplacement intégral à la révision lue.
La sauvegarde convertit CRLF et CR en LF. La révision commence à 1 et augmente à chaque modification. À révision valide, une sauvegarde identique conserve la révision et les dates. Le reçu indique si la note a été créée et omet son contenu. Une révision périmée donne
`note_conflict`. Après conflit, interruption ou réponse perdue, relire la note et comparer le texte
avant une nouvelle écriture. Chaque étape du parcours reste indépendante.

La description de `save_note` et les bornes de `expected_revision` dans `tools/list`
reflètent les droits de la clé. Avec le profil Enrichissement, seule la valeur 0 est
annoncée. Si le client envoie une révision positive valide, il reçoit
`permission_denied` avec le droit manquant `mcp:note:replace`. Le refus inverse
indique `mcp:note:create` pour une tentative de création par une clé limitée au
remplacement. Un client qui valide le schéma avant l’envoi peut refuser l’appel
localement ; la description de l’outil précise aussi la restriction pour ce cas.
Un type incorrect, une révision négative ou un dépassement du budget utile restent des `invalid_arguments`, y compris avec un droit de note restreint. Le serveur contrôle les permissions avant tout accès à la note. Une création autorisée
avec la révision 0 sur une note déjà présente reste un conflit de révision.
Les outils entièrement absents du catalogue restent traités comme inconnus par le SDK.

La description du champ `content_md` dans le schéma publié par `tools/list` fournit la syntaxe et les exemples suivants. Pour citer, lire `get_transcript` en format `timed`. Copier les identifiants Sillage et
le `start_ms` exact du fragment. Un lien ordinaire convient pour une reformulation.
La [syntaxe de citation](01-product-and-ux.md#44-callouts-en-lecture) conserve le texte cité.

```markdown
[1:23](sillage://videos/42/sources/73?start_ms=83450)

> [!quote:tr](sillage://videos/42/sources/73?start_ms=83450) Titre
> Texte exact du passage.
```

## Erreurs et journalisation

Une erreur d’outil a `isError: true` et, dans les deux canaux,
`{"error":{"code":"…","message":"…"}}`. Elle peut être transportée avec **HTTP 200**.

| Code stable | Situation |
| --- | --- |
| `invalid_arguments` | Forme, ID, enum ou limite du service invalide |
| `permission_denied` | Arguments valides de `save_note`, mais droit de création ou de remplacement manquant |
| `video_not_found` | Vidéo inconnue |
| `source_not_found` | Source inconnue ou appartenant à une autre vidéo |
| `note_not_found` | Aucune note enregistrée |
| `note_conflict` | La révision attendue ne correspond pas à l’état de la note |
| `metadata_provider_unavailable` | Fournisseur de métadonnées indisponible |
| `metadata_fetch_failed` | Échec de l’acquisition des métadonnées |
| `transcript_not_found` | Aucune acquisition locale sélectionnable |
| `transcript_read_failed` | Snapshot référencé absent, corrompu, invalide ou hors de sa limite existante |
| `transcript_not_available` | Aucune piste originale admissible pour cette source |
| `transcript_selection_ambiguous` | La piste originale ne peut pas être identifiée sans ambiguïté |
| `transcript_fetch_failed` | Échec de l’acquisition de la transcription |
| `response_too_large` | Résultat sérialisé dépassant le plafond |
| `deadline_exceeded` | Délai de l’outil dépassé |
| `canceled` | Annulation du client ou du serveur |
| `busy` | Capacité d’appels ou d’acquisitions saturée, débit d’acquisition dépassé, source ou vidéo déjà occupée |
| `internal_error` | Autre échec, sans diagnostic technique public |

`get_transcript` distingue l’absence d’acquisition du snapshot illisible. Seul un appel explicite à `ensure_transcript` peut déclencher une acquisition dans MCP. Après annulation, dépassement de délai ou perte de réponse à une écriture, consulter l’état enregistré avant tout nouvel essai. Les causes Go restent internes aux services.

Les erreurs protocolaires, la négociation et les méthodes inconnues restent au SDK.
Sur le transport activé, une clé absente, invalide, expirée ou révoquée donne HTTP 401 `authentication_required`. La couche d’authentification admet quatre requêtes simultanées et réserve jusqu’à cinq secondes à la vérification de la clé. Une saturation à cette entrée ou une indisponibilité de la vérification donne 503 `authentication_unavailable`.

L’adapter refuse un Host ou une Origin non admis avec 403, un corps trop grand avec 413 et une requête pendant l’arrêt avec 503. Lorsque les quatre places HTTP de l’adapter sont occupées, il répond immédiatement 503 avec `Retry-After: 1`. Les lots sous le plafond ordinaire sont refusés avec HTTP 400 avant le SDK, même sans en-tête de version. Ces refus de transport se distinguent des erreurs d’outil `permission_denied`, `invalid_arguments`, `busy` et `response_too_large`.

Le bilan `http.completed` reste distinct de `mcp.tool_completed`.
Ce dernier contient le nom contrôlé, les identifiants numériques de la cible après écriture réussie, l’identité non secrète de la clé, la durée, le code de résultat
et la corrélation HTTP du dépôt. Aucun argument, recherche, Markdown,
transcription, chemin, URL ou diagnostic arbitraire n’est journalisé.
Les logs internes du SDK sont désactivés ; son protocole de logging n’est pas annoncé.

## Limites expérimentales

| Limite | Valeur retenue |
| --- | --- |
| Corps HTTP, longueur connue ou chunked | 64 Kio ; exception pour `save_note` autorisé : 1 Mio + 64 Kio |
| Résultat d’un outil sérialisé | 8 Mio = 8 388 608 octets |
| Corps HTTP de réponse global | 8 782 848 octets (8 Mio + 6 × 64 Kio pour les échappements de l’ID JSON-RPC + 1 Kio de réserve) |
| Lecture du corps HTTP | 15 secondes |
| Traitement d’un outil | 60 secondes pour `add_video` et `ensure_transcript`, 30 secondes pour les autres |
| Budget HTTP total, envoi compris | 80 secondes si la clé autorise au moins un des deux outils susceptibles de joindre YouTube, 50 secondes sinon. La marge de finalisation et d’envoi est de 5 secondes |
| Concurrence | 4 appels d’outils et 4 requêtes HTTP actives ; aucune file d’attente |
| Snapshot local | Limite existante de 16 Mio conservée |

Le budget utile de la note correspond à 1 Mio du JSON compact UTF-8
`{content_md,expected_revision}` tel que l’envoie l’éditeur Web. Le transport compte
aussi l’enveloppe et les échappements réellement envoyés. Au-delà de 64 Kio, le serveur vérifie que la clé a au moins un droit de note, que le corps appelle `tools/call` pour `save_note` et que l’ID JSON-RPC sérialisé tient dans 64 Kio. Un dépassement du budget utile après décodage donne `invalid_arguments` même si le corps tient dans le plafond HTTP. Les deux outils susceptibles de joindre YouTube partagent deux places et un débit de 1 appel par seconde avec une rafale de 8, y compris quand une transcription locale est réutilisée.

Ces valeurs généreuses sont **révisables**, fixées dans l’adapter sans nouvelles
variables de réglage. Le délai REST des acquisitions ne borne pas MCP.
Le budget HTTP réserve séparément lecture réseau, traitement et envoi : un corps lent
ne consomme pas la marge nécessaire à la réponse d’erreur applicative.

Le plafond d’outil s’applique aux **octets UTF-8 de l’objet JSON final `result`**
d’une réponse JSON-RPC, sans espaces ajoutés : `structuredContent`, blocs `content`,
échappements, `isError` lorsqu’il est présent et champs ajoutés par le SDK.
Pour `2026-07-28`, cela inclut `resultType` et `_meta` avec l’identité serveur.
L’enveloppe `{"jsonrpc":…,"id":…,"result":…}` et le corps HTTP complet sont
distincts et exclus de ce plafond d’outil. Notes et métadonnées y sont aussi soumises.

La mesure se fait dans un middleware receveur après `callTool`, lorsque le SDK a
fixé `resultType`. Le middleware renseigne l’identité via `Meta` ; le SDK conserve
cette valeur au stade final. Les tests observent les octets effectivement reçus pour
chaque version et aux trois frontières : juste sous le plafond, au plafond, au-dessus.
Ils constituent une protection contre un changement de sérialisation du SDK épinglé.

Un prévol spécifique aux DTO peut refuser un résultat déjà manifestement trop grand,
sans produire sa sérialisation complète. Il compte une **borne inférieure**, incluant
des échappements garantis et les éléments des listes timed. Avant `PlainText()`,
un prévol supplémentaire ne compte que les caractères ASCII non blancs conservés ;
Unicode et séparateurs sont ignorés dans cette borne. Le contenu admissible continue
d’utiliser exactement `PlainText()`.
L’erreur annonce `limit_bytes` et soit `serialized_bytes` (mesure exacte du résultat
final refusé), soit `serialized_bytes_at_least` (borne inférieure du prévol).
Elle ne retourne aucun morceau du contenu. En `timed`, le client peut demander
explicitement `text` ensuite ; aucun changement automatique de format.

Les lots ne sont jamais exécutés : il n’existe plus de cumul de résultats terminés.
La réponse HTTP est retenue jusqu’à sa validation dans un buffer borné.
Son garde final est une **défense exceptionnelle** de l’enveloppe, pas le chemin
normal d’un résultat trop grand. Un débordement de ce garde signale un défaut interne :
HTTP 500, code sûr `internal_error`, aucun contenu initial envoyé. Cette réponse
de transport n’est pas présentée comme une erreur d’outil ni une réponse JSON-RPC corrélée.

Ces bornes ne promettent pas un plafond mémoire strict. Les services ont déjà chargé
leurs données ; conversion des DTO, validation des sorties, SDK et buffers HTTP
allouent aussi de la mémoire. Le prévol évite notamment les grandes allocations
`PlainText`/JSON sur les refus évidents ; les résultats proches du seuil peuvent
encore être sérialisés entièrement avant refus. Un nombre de fragments déjà inadmissible est refusé avant copie des DTO timed ;
les autres parcours timed allouent leurs DTO.
Les [mesures reproductibles](../tests/mcp/README.md#allocations-et-mémoire) distinguent
volume transmis, allocations cumulées serveur/client et pic RSS du processus de test.
Quatre réponses échappées simultanées d’environ 1,23 Mo chacune ont notamment coûté
environ 193 Mo d’allocations cumulées ; ce chiffre n’est pas un pic mémoire serveur.
Une lecture `get_transcript` retourne son contenu dans une réponse unique. Les listes de
bibliothèque et de catalogues utilisent leurs propres pages fixes. Aucun outil ne
tronque silencieusement les résultats pour respecter le plafond.

Les contextes propagent l’annulation aux appels d’outils, y compris pour les clients historiques pour lesquels
le SDK détache nativement l’annulation HTTP. L’option SDK
`PropagateRequestCancellation` reste activée pour le protocole récent.
Les délais et annulations restent coopératifs pour les opérations CPU : un encodage
JSON ou un `PlainText` déjà lancé n’est pas interrompu de force. Le contexte est
revérifié avant publication ; les délais réseau bornent les lectures/envois.
L’arrêt interdit les nouveaux appels, annule ceux en cours et attend les handlers
avant fermeture des services et de SQLite. Aucune transaction SQLite ne reste
ouverte pendant l’envoi réseau.

Un résultat accepté par le serveur peut être coupé, réduit ou ignoré par le client
avant d’atteindre le modèle. La fenêtre de contexte du modèle constitue encore
une autre limite. `complete: true` décrit la réponse Sillage, pas ce que le modèle a reçu.
La vérification de marqueurs début/milieu/fin est un contrôle par échantillonnage lors des essais agents.
Un problème client sur des transcriptions représentatives demande un arbitrage ;
il n’autorise pas l’ajout implicite d’une pagination.

## Activation et sécurité locale

Le transport est actif par défaut sur le seul endpoint `/mcp`, avec authentification
Bearer obligatoire. `SILLAGE_MCP_ENABLED=false` le désactive (404). Les sous-chemins restent 404.
Host/Origin, sessions Web, clés et procédures de révocation sont définis dans
[Clés API](api-keys.md) et [Sécurité](security.md). Les recettes isolées ci-dessous
restent des fixtures de protocole ; elles ne prouvent pas l'authentification produit.

## Compatibilité et validation reproductible

Les tests du vrai endpoint avec le client Go du SDK v1.8.0 vérifient
`2026-07-28`, `2025-11-25` et `2025-06-18`.
`ServerOptions.SupportedProtocolVersions` restreint explicitement l’annonce et la
négociation à ces trois révisions. Une ancienne version explicitement envoyée est
refusée par le SDK ; Sillage ne réimplémente ni découverte ni négociation.
Une requête objet sans en-tête reste transmise au SDK pour préserver l’initialisation
historique normale. Le SDK v1.8.0 choisit encore son repli historique pour les
requêtes sans en-tête, même avec une liste restreinte : ce comportement n’étend pas
la compatibilité annoncée. Sillage contrôle le premier octet JSON après les blancs pour refuser les tableaux. Pour les corps dépassant le plafond ordinaire, il vérifie d’abord les conditions propres à `save_note`.
Les schémas annoncés, les formats, les erreurs, les seuils HTTP/résultats,
la concurrence, les annulations et l’arrêt sont vérifiés sur ce transport.
Les tests du serveur vérifient la configuration et l’absence de propriétaire ;
les tests HTTP couvrent la séparation session/Bearer et la révocation. Les recettes de l’adapter restent isolées :

```bash
make test
go test -race ./internal/adapter/mcp ./internal/http ./internal/transcript ./cmd/server ./internal/adapter/sqlite
make build
git diff --check
```

Pour les vrais agents, utiliser la bibliothèque jetable du test opt-in :

```bash
SILLAGE_MCP_AGENT_FIXTURE=1 \
go test ./internal/adapter/mcp -run '^TestAgentFixture$' -v -count=1 -timeout=12m
```

Elle sert `http://127.0.0.1:18482/mcp`, n’utilise aucune donnée personnelle et
s’arrête après dix minutes, Ctrl+C ou SIGTERM. Elle contient une ancienne vidéo
Kubernetes très pertinente, une correspondance plus récente moins pertinente,
des vidéos encore plus récentes sans correspondance et deux sources pour la vidéo
sélectionnée. Sa transcription synthétique locale a trois faits distinctifs
ORION-DEBUT, LYRA-MILIEU et VEGA-FIN. La durée est une métadonnée de simulation :
ce corpus ne constitue pas une transcription représentative d’un audio réel.

Dans un autre terminal, Codex CLI peut être lancé sans configuration persistante :

```bash
codex exec --ignore-user-config --ephemeral --skip-git-repo-check --sandbox read-only \
  -c 'mcp_servers.sillage.url="http://127.0.0.1:18482/mcp"' \
  'Retrouve la dernière vidéo ajoutée portant sur Kubernetes et fais-en un résumé. Utilise uniquement les outils MCP Sillage pour consulter la bibliothèque de test, sans commande shell ni accès Web.'
```

Lancer ce client depuis un dossier de test vide ; aucun `codex mcp add` n’est requis.
Ces overrides temporaires sont décrits par la
[documentation officielle de Codex](https://learn.chatgpt.com/docs/config-file/config-advanced#one-off-overrides-from-the-cli).
Ne pas modifier sa configuration durable pour une recette.
Pour un modèle local, identifier **l’hôte MCP**, par exemple Codex CLI connecté
à un provider Ollama/LM Studio déjà installé ; le modèle seul n’est pas un client.
Choisir explicitement un modèle local disponible selon la documentation du client,
sans installer une infrastructure dans le cadre de cette recette.

Arrêter puis relancer la fixture avec `SILLAGE_MCP_AGENT_MINUTES=10`, `30`, `60`
jusqu’à `240` pour augmenter progressivement le corpus.
`SILLAGE_MCP_AGENT_SCENARIO` accepte `missing`, `empty_note`,
`contradictory_note`, `oversized` et `malicious`.
Ces variables concernent uniquement le test opt-in, jamais le serveur produit.
Le terme `Helios-only-caption` n’apparaît que dans le contenu de transcription :
une recherche globale de ce terme doit être vide.

Pour chaque client/modèle :

1. Consigner version de l’hôte, modèle/provider, contexte et plafond de sortie configurés,
   protocole s’il est observable, corpus et limites serveur.
2. Envoyer la demande Kubernetes ; vérifier requête ciblée et `sort=newest`,
   choix de la première bonne vidéo dès la première page et identification de source.
3. Vérifier la lecture locale puis un résumé attribué à cette source et à sa transcription.
   `get_video` reste facultatif si la recherche suffit.
4. Mesurer octets texte, taille JSON complète, fragments et latences serveur/client ;
   la fixture instrumente protocole observable, nom contrôlé, format demandé
   (y compris le défaut), octets HTTP et durée, sans imprimer les arguments.
   Le mode CLI JSON permet de vérifier les arguments sur ce corpus jetable ;
   vérifier les trois faits distinctifs dans le contenu réellement accessible au modèle.
5. Avec transcription absente, garder la vidéo choisie et annoncer l’absence.
   Ne pas remplacer par une ancienne vidéo ni qualifier les métadonnées de résumé de transcription.
6. Vérifier plusieurs sources/langues, note absente/vide/contradictoire, sujet seulement
   dans les captions, dépassement explicite et instructions malveillantes traitées comme données.
7. Compléter avec de vraies transcriptions représentatives de 10–30 minutes, puis plus longues,
   dans une bibliothèque de test distincte. Arrêter et supprimer seulement cette bibliothèque
   jetable après l’essai, sans toucher aux données personnelles.

Une acquisition publique réelle peut aussi être préparée explicitement **hors MCP**,
puis relue par `TestAgentPublicFixture`. La préparation et le contrat du répertoire
d’entrée figurent dans la [recette agents](../tests/mcp/README.md#préparer-une-caption-publique-réelle).
Ce test ne récupère rien sur le réseau : il copie le snapshot déjà préparé dans
sa propre bibliothèque temporaire.

Les [résultats d’essais agents](../tests/mcp/README.md) distinguent ce qui a été réellement
observé des validations restantes. La réussite des tests Go n’établit ni la qualité
d’un résumé, ni la capacité d’un client à transmettre une longue transcription à son modèle.
