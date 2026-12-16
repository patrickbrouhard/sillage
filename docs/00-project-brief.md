# Sillage — Vision et principes

## 1. Vision

Sillage est une base de connaissances personnelle, auto-hébergée et centrée sur la vidéo.
Elle permet de transformer le visionnage d’une vidéo en connaissances organisées,
contextualisées dans le temps, recherchables et réutilisables.

L’utilisateur conserve la maîtrise de ses données. Il peut travailler directement dans
Sillage et confier des tâches de consultation ou d’enrichissement à des agents IA externes.

## 2. Problème utilisateur

Une vidéo reste souvent sur sa plateforme, les notes dans un éditeur et les captures
dans un dossier. Pour retrouver une explication plusieurs mois plus tard, il faut alors
retrouver la bonne vidéo, le passage et les documents associés. Une citation isolée
peut avoir perdu son contexte ou sa provenance.

Sillage réunit ces éléments autour d’un objet `Video` stable. L’utilisateur peut revenir
à la source d’une idée et conserver son travail indépendamment du média téléchargé.

## 3. Scénarios principaux

### 3.1 Constituer sa bibliothèque

L’utilisateur ajoute une URL YouTube. Sillage identifie la source, extrait ses métadonnées
et retrouve la vidéo si elle est déjà connue. L’utilisateur organise sa bibliothèque
avec des tags et choisit les médias qu’il souhaite conserver localement.

### 3.2 Travailler sur une vidéo

Dans la fiche, l’utilisateur regarde la vidéo, parcourt ses chapitres, consulte sa
transcription et prend des notes en Markdown. Il peut citer un passage, insérer un
repère temporel ou capturer une image sans interrompre son travail de rédaction.

### 3.3 Retrouver et réutiliser une connaissance

Aujourd’hui, l’utilisateur filtre sa bibliothèque par tags, publisher et présence de contenus, recherche dans les métadonnées,
les tags directs et les notes, ou cherche un passage dans une transcription ouverte.
Il peut aussi autoriser un agent externe à lire une transcription et à rédiger une note
de synthèse en citant ses sources.

Les prochaines évolutions visent notamment à retrouver un passage depuis la recherche
globale et à réutiliser ses connaissances hors de Sillage. La [roadmap](05-roadmap.md)
précise les priorités et les [parcours actuels](01-product-and-ux.md) décrivent l’existant.

## 4. Principes produit

### 4.1 `Video` est l'objet central

`Video` représente l'objet de connaissance interne à l'application.

Une `VideoSource` décrit la provenance de la vidéo. Un `MediaFile` téléchargé
en est une représentation locale. Cette distinction permet de préserver les connaissances
lorsque le fichier change et de garder le modèle indépendant de YouTube.

### 4.2 La dimension temporelle est de premier ordre

Une vidéo est un média temporel. Le modèle doit donc traiter les timestamps comme des données métier importantes.

Les timestamps servent notamment à :

- créer une référence rapide dans une note ;
- situer une citation ;
- indexer une capture ;
- naviguer vers un passage ;
- découper la transcription ;
- interroger précisément une plage temporelle.

### 4.3 Préserver la fluidité de la prise de notes

La note Markdown reste au centre de l’espace de travail. L’utilisateur peut écrire
librement et consulter la transcription même si le lecteur est masqué. Il peut ajouter
un repère sans remplir de formulaire ni structurer chaque idée dès sa rédaction.

```markdown
[12:42](sillage://videos/5/sources/5?start_ms=762345) Comparer les deux approches.
```

La [référence temporelle](02-domain-model.md#53-références-temporelles-dans-le-markdown)
conserve la vidéo, la source et la position précise, indépendamment du libellé affiché.

### 4.4 Interopérabilité et collaboration avec les agents IA

Sillage a vocation à être exploité et enrichi aussi bien par son utilisateur que par des agents IA externes.

La capacité à permettre à ces agents de consulter, rechercher, comprendre et enrichir les connaissances constitue une orientation forte du produit.

Cette ambition repose sur des données structurées, des identifiants stables, une provenance explicite, des références temporelles précises et des opérations métier accessibles au travers d'interfaces contrôlées, notamment MCP.

Les évolutions fonctionnelles doivent prendre en considération, dès leur conception, les usages possibles par des agents externes.

Sillage reste pleinement utilisable de manière autonome, sans dépendance à un fournisseur ou à un modèle d'intelligence artificielle.

Le propriétaire choisit les droits délégués à chaque agent. Les [outils MCP](mcp.md)
réutilisent les services métier et leurs garanties. Chaque extension s’évalue selon
les usages et les [permissions nécessaires](api-keys.md).

### 4.5 Auto-hébergement et maîtrise des données

Le propriétaire héberge sa bibliothèque. Les données relationnelles sont conservées
dans SQLite et les médias, captures et transcriptions sur le système de fichiers.

Les représentations distantes et locales sont complémentaires, sans hiérarchie systématique. L'utilisateur décide de télécharger et conserver un média ; ni sa durée, ni son type, ni des captures envisagées ne déclenchent de conservation automatique. La connaissance reste indépendante du média local.

La préservation prime sur le nettoyage automatique : une absence de référence SQLite ne rend jamais un média utilisateur jetable.

### 4.6 Portabilité des connaissances

Le Markdown brut reste la référence pour les notes. Les liens temporels et les captures
peuvent dépendre de l’installation Sillage. L’objectif de l’export est de rendre le
travail réutilisable ailleurs en préservant le contexte et les originaux. Markdown est
privilégié et Obsidian servira à valider cet usage, sans dépendance à cet éditeur.

### 4.7 Architecture modulaire

Le cœur métier ne doit dépendre ni :

- de l'interface Web ;
- de HTTP ;
- de MCP ;
- de SQLite ;
- de `yt-dlp` ;
- d'un fournisseur d'IA particulier.

Les différentes interfaces et dépendances externes sont des adapters autour des services applicatifs.

Cela doit permettre plus tard d'ajouter une version desktop ou un client CLI sans réécrire le cœur.

## 5. Objectif actuel

Le MVP technique et le MVP produit sont atteints. Sillage prépare une première
distribution publique destinée à des utilisateurs qui souhaitent héberger leur propre
bibliothèque. Elle prévoit la publication du code sous licence open source et une image
Docker prête à l’emploi. La série `0.x` est privilégiée.

## 6. Limites du périmètre

La première distribution publique n’exige aucun des éléments suivants.

- multi-utilisateur complexe ;
- synchronisation temps réel ;
- gestion de rôles entre plusieurs propriétaires ;
- plateforme vidéo publique ;
- remplacement de YouTube ;
- hébergement ou streaming massif ;
- architecture distribuée ;
- PostgreSQL ou autre SGBD serveur sans besoin démontré ;
- vector database ou embeddings par défaut ;
- moteur de transcription local obligatoire ;
- application mobile native.

## 7. Critère directeur

Une fonctionnalité est cohérente avec le projet si elle aide à faire au moins une des choses suivantes :

1. **capturer** une vidéo ou une idée issue d'une vidéo ;
2. **contextualiser** cette information dans le temps ;
3. **structurer** cette information ;
4. **retrouver** cette information ;
5. **réutiliser ou interroger** cette connaissance, directement ou avec un agent IA externe.
