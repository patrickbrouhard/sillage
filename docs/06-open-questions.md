# Questions ouvertes — Sillage

La [roadmap](05-roadmap.md) fixe les orientations. Ce document distingue les modalités
des prochains jalons, les questions transversales et les pistes sans engagement de
développement. Reporter les décisions prises dans les documents de référence concernés
et retirer ou reformuler les questions résolues.

## 1. Arbitrages relatifs à la première version publique

Pour chaque jalon, quels usages par des agents IA externes justifient une évolution
des [outils MCP](mcp.md) et de leurs [permissions](api-keys.md) ?

### 1.1 Bibliothèque V2

La [bibliothèque actuelle](01-product-and-ux.md#12-bibliothèque) accepte un tag unique
dans l’URL et présente les ajouts les plus récents en premier. La liste de vidéos
n’est pas paginée. Exploiter en priorité les données et entités existantes.

- Quels critères proposer parmi les tags, publishers, personnes, dates, durées et disponibilités d’une note, d’un média ou d’une transcription ?
- Comment combiner plusieurs tags et distinguer les associations directes des relations via un publisher ?
- Quels tris proposer et avec quel ordre par défaut et quel départage ?
- Comment parcourir une grande bibliothèque et retrouver ses filtres et sa position au retour d’une fiche ?
- Quelle évolution de la liste REST en découle ? Quelles conventions partager avec la recherche ?
- Quel usage faire du point de reprise sans en déduire un état de visionnage ?

### 1.2 Recherche globale V2

La [recherche actuelle](search.md) retourne une fois chaque vidéo, avec pagination
et tri par pertinence ou date d’ajout. Elle exclut les transcriptions, y compris
dans [`search_videos`](mcp.md#search_videos). La recherche locale dans une transcription
ouverte reste un parcours distinct.

- Quelles transcriptions conservées indexer ? Comment reconstruire et actualiser la représentation dérivée, notamment si un snapshot manque, sans acquisition distante implicite ?
- Comment identifier les passages par source et position indépendamment du futur découpage d’affichage ?
- Comment traiter les termes répartis entre plusieurs passages, sources ou champs ? Comment classer les longues transcriptions ?
- Faut-il grouper les passages par vidéo ou les présenter séparément ? Quel contexte, quels extraits et quelle pagination retenir ?
- Comment ouvrir la bonne source si elle diffère de la source de travail habituelle ? Quelle priorité donner au passage demandé face au point de reprise ? Que présenter si le lecteur est indisponible ?
- Comment faire évoluer les résultats REST et MCP en préservant les usages et les limites des clients existants ?

### 1.3 Chapitres V2

Les [chapitres acquis](02-domain-model.md#chapitres-de-la-source) appartiennent à une
source et sont consultables via `get_video`. Leur actualisation remplace le chapitrage
acquis en cas de succès. Les références déjà insérées dans une note restent sous
le contrôle de l’utilisateur.

- Comment créer, déplacer, renommer et supprimer un chapitre ? Comment éditer les bornes, les intervalles vides et la dernière fin inconnue ?
- Comment distinguer les chapitres acquis du travail manuel ? Faut-il conserver un chapitrage personnalisé complet ou des modifications ciblées ?
- Comment protéger ce travail lors d’une actualisation, retrouver le découpage d’origine et gérer les modifications concurrentes ?
- Quel chapitrage afficher, exposer aux agents, insérer et exporter ?
- Quelles opérations d’écriture MCP et quelles permissions prévoir ? Les garanties nécessaires permettent-elles de les livrer dans la même tranche ?

### 1.4 Portabilité

Privilégier Markdown et vérifier la réutilisation dans Obsidian sans en dépendre.
L’export de connaissances est distinct de la [sauvegarde à froid](../README.md#sauvegarde-à-froid-sous-docker)
et d’un éventuel import.

- Exporter une vidéo, une sélection ou toute la bibliothèque ? Quels formats complémentaires et quelle organisation des fichiers seraient utiles ?
- Quelles métadonnées, associations, citations, transcriptions et versions du chapitrage inclure ?
- Comment produire une copie autonome sans modifier la note originale ? Comment adapter les URI `sillage://`, les callouts et les liens temporels en préservant la source et la position ?
- Comment inclure les captures référencées par `/api/v1/assets/{id}/content`, traiter les références entre vidéos et signaler les ressources indisponibles ?
- Comment vérifier la lisibilité et la résolution des liens hors de l’installation, dans Obsidian et dans d’autres lecteurs Markdown ?

### 1.5 Transcription V2

Les [blocs actuels](01-product-and-ux.md#52-regroupement-et-navigation-temporelle)
utilisent des intervalles fixes de dix secondes.

- Comment définir des segments lisibles, notamment sans ponctuation ? Phrases, pauses ou unités de sens ?
- Comment présenter les timestamps et préserver la précision des citations, des recherches et de la navigation lorsque les frontières changent ?
- Sur quels exemples et selon quels critères comparer la lisibilité des découpages ?

**Investigation sur la segmentation naturelle**

Comparer les frontières affichées par YouTube avec les informations JSON3 (`tStartMs`, `dDurationMs`, `tOffsetMs`, événements et fragments), ainsi qu'avec la ponctuation et les pauses éventuelles.

Aucune explication de l'algorithme de regroupement de YouTube n'est actuellement démontrée. Aucune méthode de segmentation naturelle ni de reconnaissance des interlocuteurs n'est retenue.

Référence de recherche : [E2E Segmenter — Google Research](https://research.google/pubs/e2e-segmenter-joint-segmenting-and-decoding-for-long-form-asr/).

### 1.6 Première distribution publique

Le code sera publié sous licence open source et une image Docker prête à l’emploi sera
proposée. Le [déploiement actuel](../README.md#démarrage-rapide-avec-docker) repose
sur une construction locale pour Linux AMD64. La diffusion du logiciel et l’exposition
réseau d’une instance personnelle sont des choix distincts.

- Quelle licence open source et quelles modalités de diffusion retenir ?
- Quel numéro privilégier dans la série `0.x` ? Comment versionner les images et publier les changements ?
- Quel registre, quelles architectures et quels environnements prendre en charge ?
- Quels critères de publication fixer ? Quels parcours d’installation, de mise à jour, de migration et de restauration valider ?
- Quels essais réels prévoir pour YouTube, les navigateurs, les clients MCP et l’authentification ?
- Quelle documentation proposer pour le démarrage, l’exploitation, la sécurité, le signalement de problèmes et la maintenance des dépendances externes ?

## 2. Questions transversales

### 2.1 Identité et sources vidéo

`Video` représente l'objet métier indépendant de ses `VideoSource`. Un `MediaFile` constitue une représentation physique locale, pas une nouvelle vidéo.

Questions ouvertes :

- Comment identifier qu'une source provenant d'une autre plateforme correspond à une `Video` existante ?
- Faut-il permettre d'associer plusieurs sources externes à une vidéo existante, et selon quelles règles ?
- Comment gérer les métadonnées divergentes entre plusieurs sources d'une même vidéo ?
- Faut-il introduire une source principale persistée, ou conserver un choix dépendant du contexte ?
- Pour une véritable `VideoSource` locale, quelle identité, quelle déduplication et quelles métadonnées retenir ?
- Comment distinguer l'import d'un fichier local de la conservation d'un `MediaFile` téléchargé depuis une source distante ?
- Quelles plateformes ou catégories de sources supplémentaires justifieraient une implémentation ?

Le support des sources locales et des providers supplémentaires reste distinct de la lecture des fichiers déjà téléchargés, qui est implémentée.

### 2.2 Métadonnées et publishers

Questions ouvertes :

- Quels champs de métadonnées supplémentaires sont réellement utiles ?
- Quels champs peuvent être rafraîchis depuis leur source, et selon quelle politique : manuelle, automatique ou périodique ?
- Comment préserver les modifications utilisateur lors d'un rafraîchissement ?
- Faut-il permettre des surcharges utilisateur, notamment pour le titre affiché ?
- Comment choisir le titre représentatif d'une vidéo possédant plusieurs sources ?
- Quelle sémantique attribuer aux futures dates de modification d'une vidéo, en distinguant changements utilisateur et rafraîchissements externes ?
- Comment rafraîchir les métadonnées d'un `Publisher`, notamment lorsque son nom est absent ?
- Comment identifier les publishers des futurs providers ?
- Comment protéger les associations explicites de personnes et de publishers lors des actualisations ?
- Faut-il représenter les collaborations, rôles ou organisations liés aux contenus ?

Ces possibilités ne doivent pas introduire de rapprochement automatique entre personnes et publishers sans règle métier explicite.

### 2.3 Temps, références et provenance

Les références temporelles utilisent actuellement des identités explicites de vidéo et de source, avec un `start_ms`. Les captures sont également rattachées à leur source.

Questions ouvertes :

- Comment représenter une plage temporelle avec début et fin facultative, notamment via le paramètre réservé `end_ms` ?
- Comment ajuster les bornes d'une plage depuis l'interface ?
- Une annotation structurée doit-elle référencer directement une `VideoSource`, une timeline de référence ou une autre abstraction ?
- Comment gérer les références entre sources dont les timelines ne correspondent pas exactement ?
- Faut-il permettre l'ouverture d'une autre fiche vidéo ou d'une autre source depuis une référence temporelle, avec quelles règles de confirmation et de navigation ?
- Comment rattacher temporellement de futurs assets ou clips à leur source d'origine ?
- Dans quels cas une synchronisation ou une conversion entre timelines serait-elle nécessaire ?

Aucun modèle générique de timeline ni mécanisme de synchronisation inter-sources n'est décidé.

### 2.4 SQLite et migrations

Les identités, le driver SQLite et le système initial de migrations sont déjà choisis et implémentés.

Restent à évaluer :

- Quels index supplémentaires seront nécessaires avec l'augmentation du volume de données ?
- L'activation du mode WAL apporte-t-elle un bénéfice réel pour les usages concurrents de Sillage ?
- À partir de quel niveau de complexité faudrait-il envisager Goose ou un autre outil de migrations ?
- Comment sécuriser les migrations sur une base contenant des données utilisateur importantes ?
- Comment compléter la sauvegarde à froid du répertoire de données ?
- Quels tests de restauration et de migration sont nécessaires avant une distribution plus large ?

### 2.5 Cycle de vie et suppression des données

Questions ouvertes :

- Au-delà des règles en vigueur pour les vidéos, les médias et les tags, quelle politique adopter pour les autres entités : suppression physique, cascade contrôlée ou suppression logique ?
- Comment supprimer une personne ou un publisher sans perdre ou altérer les associations utilisateur encore pertinentes ?
- Une fusion de tags apporterait-elle un bénéfice au-delà du renommage et de la suppression explicites ?
- Comment distinguer les données utilisateur durables des caches et représentations techniques pouvant être reconstruits ?

Les règles de conservation déjà implémentées ne doivent pas être modifiées implicitement par l'introduction d'une opération de nettoyage.

### 2.6 Transcriptions et snapshots

Les transcriptions sont actuellement persistées avec un snapshot JSON3 local après acquisition réussie. Le GET ne déclenche pas de nouvelle acquisition distante.

Questions ouvertes :

- Les snapshots doivent-ils constituer des archives durables ou des caches supprimables ?
- Quelle politique de rétention appliquer aux anciennes versions et aux fichiers devenus orphelins ?
- Faut-il permettre un emplacement de stockage configurable, notamment sur un NAS ?
- Que faire lorsqu'une transcription existe en base mais que son snapshot local et sa source distante sont indisponibles ?
- Le contrat de consultation doit-il évoluer si les snapshots ne sont plus systématiquement conservés ?
- Une future sélection explicite de pistes nécessite-t-elle la persistance d'un identifiant de piste propre au provider ?
- Faut-il proposer des outils de vérification et de réparation des transcriptions stockées ?

### 2.7 Assets et organisation des fichiers

Questions ouvertes :

- Faut-il permettre de configurer séparément les emplacements des médias, captures, transcriptions et autres données volumineuses ?
- Comment inventorier et retrouver les fichiers sans référence persistante ?
- Quelle politique de sauvegarde et de restauration garantirait la cohérence entre SQLite et les fichiers ?
- Quels outils de maintenance seraient utiles pour identifier des fichiers manquants, abandonnés ou corrompus ?

### 2.8 Exploitation et extensions de MCP

Le catalogue de lecture et d’enrichissement, les permissions et la confirmation des clés d’écriture sont définis dans [MCP](mcp.md) et [Clés API](api-keys.md). Les questions ouvertes portent sur l’exploitation et les extensions du transport.

- Quelle configuration HTTPS et reverse proxy documenter pour le déploiement homelab ?
- Si des clients tronquent les transcriptions représentatives, faut-il agir sur leur
  configuration, les plafonds ou un futur contrat de lecture de contenus longs ?
- Quels besoins concrets justifieraient resources, opérations longues ou autres capacités
  supplémentaires, sans les anticiper dans la V1 ?

### 2.9 Identité et administration

Le propriétaire unique et la bibliothèque unique, la connexion locale autonome et
la connexion OIDC conduisant à cette même identité sont implémentés.
A1 + A2 sont définis dans [Sécurité](security.md), A3.1 dans [Configuration](configuration.md). A3.2 fournit OIDC, avec possibilité
de désactiver le login Web local tout en conservant une récupération administrative.

Restent ouverts :

- Quel parcours d’association interactive proposer dans une éventuelle évolution A3.3, lorsque l’autorité déclarative ne l’administre pas ?
- Quels éléments de l'identité visuelle restent à stabiliser ?
- Un besoin réel justifiera-t-il un jour plusieurs utilisateurs ou bibliothèques ?

Aucune architecture multi-utilisateur n'est anticipée.

## 3. Pistes futures non planifiées

Les questions de sources supplémentaires et d’exploitation figurent aussi dans les
[questions transversales](#2-questions-transversales).

### 3.1 Notes et annotations

Sillage possède actuellement une note Markdown principale facultative par vidéo, avec sauvegarde et contrôle de révision. Les références temporelles Markdown ne constituent pas des `Annotation` structurées.

Questions ouvertes :

- Une `Annotation` doit-elle toujours être distincte du Markdown ?
- Peut-on transformer explicitement une référence temporelle Markdown en annotation structurée ?
- Comment représenter et modifier une annotation depuis la note ?
- Faut-il permettre la création d'annotations indépendantes de la note ?
- Faut-il prévoir des types d'annotations ou une catégorisation ?
- Dans quels cas plusieurs notes par vidéo seraient-elles utiles ?
- Faut-il permettre la suppression explicite d'une note, avec quelle sémantique pour une note vide ou absente ?
- Un historique des versions de notes apporterait-il une valeur suffisante au-delà du contrôle de révision existant ?

Ne pas introduire de synchronisation automatique entre Markdown et annotations sans avoir défini et testé le workflow correspondant.

### 3.2 Conservation et maintenance des médias

Le téléchargement volontaire, la conservation d'un `MediaFile`, ses métadonnées techniques, la suppression explicite et la lecture locale sont implémentés.

Questions ouvertes :

- Faut-il permettre de réanalyser les anciens fichiers pour compléter leurs métadonnées techniques ?
- Quelle politique adopter pour la modification ou la correction manuelle de certaines métadonnées, notamment la langue audio ?
- Comment détecter les fichiers orphelins, les temporaires abandonnés et les suppressions individuelles de médias interrompues hors manifeste de suppression vidéo ?
- Comment proposer leur récupération, leur rattachement ou leur suppression après confirmation ?
- Comment importer et rattacher des médias déjà présents sur le disque ?
- Faut-il permettre plusieurs représentations d'une même source : différentes qualités, formats ou pistes audio ?
- Faut-il proposer le téléchargement audio seul ?
- Quelles limites de stockage, de concurrence et de ressources introduire si les besoins augmentent ?
- Un système de jobs persistants, de file d'attente ou de reprise après interruption serait-il justifié pour certaines opérations longues ?

La maintenance ne doit pas entraîner de suppression automatique de données conservées volontairement sans politique explicitement approuvée.

### 3.3 Lecture et compatibilité

La lecture locale repose actuellement sur le lecteur HTML5 natif. Les fichiers téléchargés ne sont pas automatiquement convertis.

Questions ouvertes :

- Quelle politique adopter pour les fichiers dont le conteneur ou les codecs ne sont pas pris en charge par un navigateur ?
- Faut-il proposer une conversion explicite, un format alternatif ou un avertissement de compatibilité ?
- Quels profils et codecs faut-il tester sur les navigateurs cibles ?
- Comment gérer à terme les préférences de qualité, de piste audio et de sous-titres ?
- Faut-il proposer la lecture audio en arrière-plan lorsque le panneau vidéo est masqué ?

Les problèmes éventuels de compatibilité doivent être évalués avant de décider d'introduire une chaîne de transcodage.

### 3.4 Captures et bibliothèque d’images

La génération de captures PNG, leur conservation sous forme d'`Asset`, leur insertion et réinsertion dans la note et le catalogue Images par vidéo avec agrandissement sont implémentés. Les règles actuelles de consultation figurent dans [Product & UX](01-product-and-ux.md#67-images-de-la-vidéo).

Évolutions à étudier :

- Import d'images externes.
- Suppression explicite des assets et gestion de leurs références.
- Sélection et insertion de plusieurs captures.
- Navigation vers le passage vidéo correspondant à une capture.
- Gestion des captures dont la génération continue après navigation.
- Indicateurs d'activité accessibles en dehors de la page d'origine.

Questions techniques :

- Quel degré de fidélité temporelle et visuelle peut être garanti selon les sources, formats et cadences ?
- Quelle politique de quotas, de reprise et de rétention adopter si des caches de captures sont introduits ?
- Pour une future suppression individuelle d’asset, faut-il proposer des avertissements sur les références Markdown ? La suppression de la vidéo propriétaire laisse déjà les autres notes inchangées.

#### Piste : usages des assets dans les notes (non décidée)

Le compteur actuel d'Images analyse le brouillon Markdown de la note courante tant que le sélecteur est ouvert. Il aide à repérer les captures déjà insérées et suit les modifications non sauvegardées, sans offrir de vue globale sur les usages.

**Orientation à explorer, sans engagement d'implémentation :** envisager une projection SQLite reconstructible des références d'`Asset` dans les notes **enregistrées**, plutôt qu'une association métier modifiable indépendamment du texte.

Le Markdown resterait la source de vérité. Une relation note (identifiée par `video_id`) / asset pourrait conserver le nombre d'occurrences, y compris lorsqu'une note cite un asset d'une autre vidéo.

À l'image de l'index FTS5, cette projection pourrait être recalculée lors d'une sauvegarde acceptée modifiant la note, dans la même transaction, et reconstruite à partir des notes existantes. Elle compléterait le compteur local, qui continuerait à refléter le brouillon en cours d'édition.

Cette projection pourrait alimenter une future galerie globale : nombre d'utilisations, notes et vidéos référençant une image, captures **sans référence dans les notes enregistrées**. Une capture non référencée n'est pas nécessairement inutile, ni un fichier orphelin sur le disque ; cet état n'autoriserait aucune suppression automatique.

**Questions avant décision :**

- Quelle sémantique donner aux occurrences (images réellement rendues, références indirectes, callouts) et comment assurer la cohérence entre les parseurs Markdown Go et React ?
- Une analyse à la demande des notes enregistrées serait-elle suffisante, ou le volume et les usages justifieraient-ils une projection persistée ?
- Quels contrats de consultation, garanties de reconstruction et traitements des conflits de sauvegarde seraient nécessaires ?

Aucune table, API, fonctionnalité de gestion ni échéance ne sont décidées. L'indexation d'autres références Markdown (temps, citations, annotations, clips) reste une piste distincte, sans abstraction générique anticipée.

### 3.5 Clips vidéo durables

**Piste exploratoire, sans modèle ni implémentation décidés.**

Workflow envisagé : conserver un média complet, identifier des passages utiles, produire des clips durables, puis éventuellement supprimer le média complet sans perdre les clips et les connaissances associées.

Questions ouvertes :

- Un clip doit-il être représenté par une extension d'`Asset`, un `MediaFile` ou une nouvelle entité ?
- Quelle identité et quelle provenance conserver ?
- Comment représenter la source d'origine et les bornes temporelles canoniques ?
- Quelle précision de découpe garantir ?
- Dans quels cas un réencodage serait-il nécessaire ou acceptable ?
- Comment insérer, consulter et naviguer vers un clip depuis une note Markdown ?
- Les références doivent-elles utiliser la timeline du clip, celle de la source d'origine ou les deux ?
- Comment conserver un clip indépendamment du fichier complet ayant permis sa génération ?
- Comment gérer sa suppression, ses références et ses éventuels échecs de génération ?
- Comment protéger le média complet pendant une génération concurrente avec sa suppression ?
- L'export d'un clip vers un fichier externe doit-il constituer une fonction distincte de sa conservation interne ?

Aucune migration, API, opération de découpe ou fonction d'export ne découle automatiquement de cette piste.

### 3.6 Workspace et navigation

Le workspace dispose actuellement de panneaux Lecteur, Note et Transcription, d'une lecture YouTube/Local et d'une interface responsive. Les récentes refontes ont également introduit les onglets Note/Informations, la navigation globale, l'en-tête compact et les surfaces vidéo 16:9.

Évolutions à étudier :

- Redimensionnement manuel des panneaux et séparation déplaçable.
- Arbitrage entre largeur du lecteur, ratio vidéo et hauteur disponible lors d'un redimensionnement.
- Possibilité de détacher le lecteur dans une autre fenêtre.
- Préférences de disposition du workspace, si un besoin réel apparaît.
- Système global de notifications temporaires, distinct des messages contextuels existants.
- Raccourcis clavier supplémentaires et éventuelle personnalisation.
- Paramétrage éventuel des seuils de reprise, selon les besoins réels.
- État de visionnage des vidéos, historique et statistiques, distincts du point de reprise.

La reprise par source entre sessions est définie dans [Product & UX](01-product-and-ux.md#68-reprise-de-lecture-entre-sessions). Les garanties pour les directs et timelines mobiles restent à concevoir.

Les validations manuelles non encore réalisées sur certains environnements constituent des tâches de recette, pas des décisions de conception.

### 3.7 Éditeur Markdown et références enrichies

CodeMirror intègre déjà plusieurs améliorations de présentation : callouts, références temporelles compactes, navigation en Édition, Live Preview des titres ATX H1–H6 racine et de l’emphase, typographie commune et conservation de la session d'édition.

Questions ouvertes :

- Jusqu'où aller vers une présentation de type Live Preview, inspirée notamment d'Obsidian ?
- Quels éléments Markdown supplémentaires mériteraient une représentation visuelle enrichie ?
- Quelles règles de révélation conviendraient aux futurs éléments, notamment Setext et titres imbriqués, en préservant le curseur, les sélections, Undo/Redo et l'autosauvegarde ?
- Comment présenter et éditer les futures plages temporelles ?
- Faut-il permettre l'insertion rapide de différents objets depuis un menu commun : image, référence temporelle, citation, annotation ou clip ?
- Faut-il enrichir les actions de copie et d'export pour produire un Markdown plus facilement exploitable hors de Sillage ?

Toute évolution doit préserver le Markdown brut comme source de vérité et les garanties actuelles de l'éditeur.

### 3.8 Transcriptions avancées

Sillage propose actuellement la consultation, la recherche locale, la sélection et la citation de transcriptions automatiques YouTube, avec regroupement de présentation fixe.

Questions ouvertes :

- Faut-il permettre la sélection manuelle d'une autre piste de transcription ?
- Comment présenter plusieurs langues ou différentes provenances pour une même vidéo ?
- Faut-il prendre en charge les sous-titres manuels, les traductions ou les transcriptions corrigées ?
- Comment distinguer un contenu source d'une version enrichie ou corrigée ?
- Faut-il introduire une synchronisation automatique entre la position du lecteur et le défilement de la transcription ?
- Comment identifier les changements d'interlocuteur si le besoin apparaît, sans supposer que JSON3 fournit une diarisation fiable ?

#### Reconnaissance vocale

- Quel moteur STT envisager lorsqu'aucune transcription exploitable n'est disponible ?
- Faut-il générer des transcriptions localement, via un service distant ou les deux ?
- Comment représenter leur provenance, leurs langues et leurs éventuelles corrections ?
- La diarisation doit-elle être envisagée comme une fonctionnalité distincte ?

Aucun moteur STT ni modèle de diarisation n'est choisi.

### 3.9 Gestion des entités et classement

Questions ouvertes :

- Comment exposer complètement dans l'interface Web les publishers et personnes déjà disponibles par REST ?
- Comment présenter la distinction entre une personne, ses vidéos directement associées et celles publiées par ses publishers ?
- Faut-il proposer des tags hiérarchiques, des alias, des catégories ou des couleurs individuelles ?
- Quelles fonctions de gestion avancée du catalogue de tags seraient réellement utiles ?

Autres pistes de classement à évaluer selon les usages :

- Collections et playlists.
- Favoris.
- États de visionnage et exploitation éventuelle de la progression dans la bibliothèque.
- Vues sauvegardées.
- Relations supplémentaires entre vidéos, personnes et publishers.

Le besoin réel doit guider la priorité de ces fonctionnalités.

### 3.10 Choix techniques d’interface

- Un framework CSS supplémentaire, comme Tailwind, apporterait-il un avantage suffisant par rapport aux styles existants ?
- Dans quels cas une bibliothèque de composants ou de lecteurs justifierait-elle une nouvelle dépendance ?
- Quels besoins concrets pourraient motiver une évolution de l'architecture frontend actuelle ?

Aucune adoption de framework supplémentaire n'est décidée.

### 3.11 API et recherche

La pagination de la recherche et ses deux tris existent déjà. Pour les autres parcours,
partir des besoins réels avant de généraliser les contrats REST.

- Quels clients justifieraient à l’avenir un accès d’intégration à REST ? Aujourd’hui REST exige une session Web et les clés d’intégration sont réservées à MCP. [Sécurité](security.md)
- Contrats supplémentaires pour les futures annotations, clips, imports et fonctions de gestion.

Pour les évolutions de la recherche au-delà des passages de transcription :

- Quels filtres avancés et tris configurables apporteraient un bénéfice concret ?
- Faut-il proposer correction orthographique, expressions exactes ou recherche instantanée ?
- Quels besoins justifieraient une segmentation linguistique supplémentaire, des alias ou une recherche sémantique ?

### 3.12 Import, restauration et intégrations

- Quelle procédure guidée ou automatisée proposer pour restaurer l'ensemble des données sur une autre installation ? La [restauration manuelle à froid](../README.md#sauvegarde-à-froid-sous-docker) est déjà documentée.
- Faut-il proposer un outil de migration ou d'import depuis d'autres applications ? Quels formats prendre en charge ?
- Faut-il envisager une application desktop native, éventuellement avec Wails ?
- Une extension navigateur facilitant l'ajout de vidéos serait-elle utile ?
- Quelles intégrations externes mériteraient d'être développées ?

## 4. IA intégrée

Le développement est reporté indéfiniment. Ces réflexions sont conservées pour une
éventuelle réévaluation. Les agents IA externes peuvent déjà consulter et enrichir
Sillage via MCP.

### 4.1 Intégration et fournisseurs

Questions ouvertes :

- Quel provider ou modèle utiliser en priorité ?
- Faut-il permettre plusieurs providers locaux et distants ?
- Quelle interface commune est nécessaire entre les différents moteurs ?
- Comment gérer la configuration, les identifiants et les éventuelles limites d'utilisation ?
- Quelle place donner aux traitements locaux ou hors ligne ?

### 4.2 Résultats et provenance

Fonctions candidates : résumés, suggestions de tags, chapitrage généré, questions/réponses, extraction d'informations et enrichissement des transcriptions.

Questions ouvertes :

- Quels résultats conserver et à quelle vidéo, source ou transcription les rattacher ?
- Une entité `AIArtifact` est-elle justifiée, et sous quelle forme ?
- Comment conserver les prompts, paramètres et modèles utilisés ?
- Comment gérer le versionnement et la régénération ?
- Quelle provenance faut-il conserver ?
- Comment faire valider les tags ou informations générés ?
- Comment distinguer les données source des interprétations et corrections produites par une IA ?

### 4.3 Recherche et traitement de contenus longs

- Comment gérer les limites de contexte sur de longues transcriptions ?
- Faut-il utiliser des embeddings, une recherche hybride ou d'autres mécanismes de récupération ?
- Dans quels cas une base vectorielle serait-elle réellement nécessaire ?
- Comment relier les réponses générées à des passages vérifiables, avec leurs sources et timestamps ?

- Si des artefacts IA sont un jour conservés, comment les intégrer aux résultats ?
