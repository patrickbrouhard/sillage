# Clés API et intégrations MCP

Sillage conserve un propriétaire et une bibliothèque uniques. Les clés sont des
identifiants individuels d'intégration, indépendants des sessions Web et du fournisseur
OIDC. Le droit de base `mcp:read` donne accès aux sept lectures sur
l'ensemble de la bibliothèque. Les clés existantes couvrent aussi les trois outils
de découverte et de consultation paginée. Aucun accès REST ou administratif par clé n'est accepté.

## Administration Web

Navigation → Paramètres · Clés API permet de créer, consulter les métadonnées et
révoquer les clés individuellement ou globalement, sans arrêter le serveur.
La liste présente le nom, le niveau déduit des permissions effectives, le statut (active, expirée ou révoquée) et les dates de création et d’expiration. La révocation prime sur l’expiration dans l’affichage. Le menu « ••• » donne accès aux libellés des permissions et à la révocation individuelle. La révocation globale est située sous la liste.

« Nouvelle clé » ouvre le formulaire avec le profil Lecture seule sélectionné. Accès complet inclut le remplacement des notes. Enrichissement ajoute du contenu et préserve les notes existantes. Personnalisé permet de sélectionner les cinq opérations d’écriture. La lecture est commune à toutes les clés. Pour un profil avec écriture, « Continuer » affiche le récapitulatif et la confirmation d’identité dans la même fenêtre.

Le nom est obligatoire (128 octets UTF-8 maximum, sans espaces périphériques, CR, LF ou NUL). Le champ natif de date et d’heure utilise l’heure locale du navigateur. La date transmise à l’API doit être future à l’émission. Cocher « Sans expiration » désactive ce champ. Un avertissement accompagne toute sélection qui permet de remplacer des notes.
Le secret est affiché une seule fois après création et disparaît à la fermeture de
la fenêtre, au départ de la page, au verrouillage ou lors d'un remplacement de session.
Une sonde périodique ou un retour de focus confirmant la même session conserve le secret
et n'invalide pas une création en attente.
Il n'est pas conservé dans le stockage du navigateur. La copie exige un contexte
accepté par le navigateur ; une sélection manuelle reste possible.

Une erreur réseau peut masquer une création réussie. Aucune mutation n'est rejouée
implicitement : actualiser la liste, révoquer la clé dont le secret est perdu, puis
créer sa remplaçante. La rotation consiste à créer une nouvelle clé, vérifier le client,
puis révoquer l'ancienne. Il n'existe pas de réaffichage ni de réactivation du secret.

### API d’administration

Toutes les routes ci-dessous sont relatives à `/api/v1/api-keys`. Elles exigent une session Web valide. Les mutations exigent aussi le jeton `X-CSRF-Token` et les contrôles d’origine habituels.

| Méthode et route | Requête et réponse |
| --- | --- |
| `GET` sur la collection | 200, tableau de métadonnées |
| `POST` sur la collection | `{name, expires_at?}`. Crée une clé de lecture seule. 201 avec `{key, secret}` |
| `POST /confirm` | `{name, expires_at?, permissions, method, password?}`. 200 avec `{confirmation}` en local ou `{confirmation, url}` pour démarrer la confirmation OIDC |
| `POST /issue` | `{confirmation}`. Consomme la preuve et crée la clé avec les paramètres confirmés. 201 avec `{key, secret}` |
| `POST /cancel-confirmation` | `{confirmation}`. Annule la demande de la session, de manière idempotente. 204 |
| `DELETE /{id}` | Révocation idempotente. 204 |
| `POST /revoke-all` | Révocation de toutes les clés présentes lors de la transaction. 204 |

Les objets JSON de commande exigent `Content-Type: application/json` et refusent les champs inconnus. Le corps est limité à 4 Kio pour la création directe et à 8 Kio pour `confirm`, `issue` et `cancel-confirmation`. `expires_at` accepte un instant RFC 3339 ou `null` (sans expiration).

Chaque entrée de la liste et l’objet `key` renvoient `id`, `name`, `permission` (toujours `mcp:read`), `created_at`, `expires_at` et `revoked_at`. Les deux derniers champs sont nullables. Le champ facultatif `write_permissions` contient les droits triés, séparés par un espace. Les clés émises avant l’introduction des écritures conservent la lecture seule.

### Délégation des écritures

| Permission | Outil et portée |
| --- | --- |
| `mcp:video:add` | `add_video` importe les métadonnées YouTube |
| `mcp:transcript:ensure` | `ensure_transcript` réutilise ou acquiert la transcription |
| `mcp:tags:add` | `add_tags` ajoute des tags directs à la vidéo |
| `mcp:note:create` | `save_note` crée la note avec la révision attendue 0 |
| `mcp:note:replace` | `save_note` remplace la note à sa révision positive courante |

Le profil « Enrichissement » sélectionne les quatre premiers droits. La commande `confirm` attend dans `permissions` un tableau contenant au moins un de ces cinq identifiants d’écriture. Le serveur élimine les doublons. Les libellés des profils restent propres à l’interface. Le catalogue MCP expose `save_note` dès que la clé possède l’un des deux droits de note. [Comportement d’un appel interdit](mcp.md#enrichissement)

La politique de l’instance détermine les méthodes proposées à la seconde étape. En mode `local`, « Confirmer et créer » envoie `method: "local"` et le mot de passe courant dans `password`, puis enchaîne l’émission après confirmation. En mode `oidc`, le formulaire envoie `method: "oidc"` sans mot de passe, ouvre l’URL du fournisseur dans une autre fenêtre et fournit aussi un lien. La politique `both` offre le choix.

Le parcours OIDC utilise le navigateur, la session d’origine, `state`, PKCE et `nonce`. Sillage demande `max_age=0` et vérifie l’identité configurée ainsi que `auth_time` dans le jeton signé. L’instant d’authentification doit être compris entre le début de la demande moins 30 secondes et l’instant de vérification plus 30 secondes. Le callback marque la demande comme confirmée. L’utilisateur revient ensuite dans la fenêtre Sillage et choisit « Créer une clé ».

La demande reste utilisable au plus dix minutes et est liée à la session Web. Revenir au formulaire ou fermer la modale annule une confirmation connue. L’émission consomme la preuve une seule fois et reprend le nom, l’expiration et les permissions figés côté serveur. La transaction d’insertion revérifie la session et ses échéances.

### Erreurs de gestion des clés

Les refus de l’API Web utilisent `error.code`. Les contrôles de session et d’origine peuvent refuser la requête avant la lecture de la commande. [Contrôles communs](security.md#routes-csrf-et-diagnostics)

| HTTP | Codes et situation |
| --- | --- |
| 400 | `invalid_key` pour un corps invalide ou trop grand, des droits invalides ou des métadonnées refusées en création directe. `invalid_method` pour une combinaison méthode/mot de passe invalide. `key_not_issued` si l’insertion après consommation de la preuve échoue. `oidc_failed` pour un retour OIDC invalide, y compris un jeton sans preuve de fraîcheur suffisante |
| 401 | `authentication_required` pour une session absente ou invalide |
| 403 | `invalid_host` ou `csrf_invalid` pour les contrôles Web. `confirmation_failed` pour une preuve locale refusée ou une session OIDC incompatible. `method_disabled` si la politique refuse le démarrage OIDC. `confirmation_required` pour une émission sans preuve confirmée, encore valide et liée à la session |
| 415 | `invalid_content_type` pour un type de contenu autre que JSON sur les routes à corps JSON |
| 429 | `login_limited` lorsque les tentatives locales, les vérifications de mot de passe ou les demandes de confirmation atteignent leurs limites |
| 503 | `authentication_unavailable` pour un service d’authentification indisponible. `oidc_unavailable` si le démarrage OIDC est indisponible ou limité |

### Révocation et conservation

Les secrets sont générés aléatoirement et seule leur empreinte SHA-256 est persistée.
Les clés révoquées restent visibles pour faciliter la réconciliation. Aucun secret
ou empreinte n'est journalisé. La vérification relit SQLite à chaque requête ; une
panne ferme l'accès avec 503. Une révocation interdit les nouvelles vérifications,
sans reprendre les données déjà envoyées ni annuler un appel déjà autorisé.

## Activation MCP

MCP est actif par défaut sur `/mcp`, avec Bearer obligatoire.
`SILLAGE_MCP_ENABLED=false` désactive le transport et renvoie 404. Les sous-chemins restent inexistants. Un cookie Web seul est refusé.
Les contrôles Host/Origin utilisent l'origine canonique `SILLAGE_PUBLIC_URL` : HTTP
loopback ou HTTPS explicitement configuré. Aucun en-tête de proxy ne fait autorité.
La terminaison TLS et l'exposition homelab ne sont pas fournies par cette tranche.

Exemple de configuration Codex (secret dans l'environnement du processus client) :

```toml
[mcp_servers.sillage]
url = "http://127.0.0.1:8080/mcp"
bearer_token_env_var = "SILLAGE_MCP_TOKEN"
```

En développement avec Vite :

```bash
make dev-api
# Dans un autre terminal :
make web-dev
```

`make dev-api` utilise par défaut `SILLAGE_PUBLIC_URL=http://127.0.0.1:5173`.
Une variable d’environnement explicitement définie conserve sa valeur. Le binaire
lancé directement conserve son défaut propre ; le Makefile ne charge pas `.env`.

Configurer le client MCP sur `http://127.0.0.1:5173/mcp`. Vite relaie `/mcp` et
ses sous-chemins vers Go en conservant Host et Origin, comme pour REST. L'accès direct
au port 8080 avec son Host habituel reste refusé lorsque l'origine canonique est 5173.
Il ne faut pas ajouter d'autorité alternative ni activer `changeOrigin`.
La recette `python3 tests/mcp/vite.py` vérifie ce parcours sur une base jetable,
après `make build`, sur des ports isolés sans arrêter un développement en cours.

La clé voyage uniquement dans `Authorization: Bearer …`, jamais dans une URL.
Aucun parcours OAuth MCP n'est annoncé. Les [contrats MCP](mcp.md) décrivent les opérations disponibles.

## Autorité et récupération

Les clés sont administrées en base, même si l'identité du propriétaire est déclarative.
Les modifications de nom, mot de passe, politique locale/OIDC, issuer, subject, client
ID ou secret client préservent les clés. Elles conservent les effets existants sur les
sessions Web. `owner recover`, `owner recover-auth` et `owner release` préservent
également les clés : récupérer l'accès ne signifie pas traiter une compromission.

Après compromission ou transfert réel de propriété, arrêter le serveur puis lancer :

```bash
./bin/sillage security-reset
```

La commande exige un terminal et la confirmation `RESET`. Elle utilise la même base
`data/sillage.db`, révoque sessions et clés atomiquement, et invalide les connexions
en cours sans modifier l'autorité déclarative ou la configuration OIDC. Elle reste
disponible en mode managed. Corriger les identifiants compromis avant redémarrage.
Une restauration de sauvegarde peut restaurer des accès anciens : effectuer cette
réinitialisation avant réouverture. Révoquer toutes les clés depuis le Web ne révoque
pas les sessions et ne constitue donc pas une récupération complète après incident.
