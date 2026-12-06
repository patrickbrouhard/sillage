# Recette manuelle — lecteurs vidéo et workspace

## Objet

Cette recette vérifie les comportements des lecteurs **YouTube réel** et **Local** que les tests automatisés ne couvrent pas entièrement, ainsi que les interactions critiques avec le workspace.

- **Parcours essentiel** : à rejouer après une modification du lecteur, de sa barre de commandes ou de la composition du workspace.
- **Scénarios ciblés** : à sélectionner selon les composants ou contrats modifiés. Il n'est pas nécessaire de tous les exécuter après chaque changement mineur.
- Un test Playwright avec un lecteur YouTube simulé ne constitue pas une validation du comportement de l'iframe réelle dans Brave.
- Ce document est une **recette à exécuter**, pas une déclaration de tests réussis. Consigner les résultats dans la PR ou le ticket concerné.

## Préparation

- Utiliser **Brave sous Windows**, une vidéo YouTube accessible et un fichier effectivement téléchargé par Sillage via yt-dlp. Prévoir également une vidéo sans fichier local.
- Prévoir si possible un média long pour les seeks, et des vidéos **16:9, 4:3 et portrait** pour l'affichage. Les contrôles propres aux codecs ne valent que pour les formats réellement essayés.
- Vérifier au minimum un viewport desktop (par exemple 1920 × 1080) et un mobile étroit (375 ou 320 px). Adapter les autres tailles et le zoom au changement testé.
- Pour les scénarios de téléchargement, suppression, réseau ou concurrence, utiliser des données de test dont la perte est acceptable.

## 1. Parcours essentiel

- [ ] **Ouverture et sélection initiale** : avec fichier disponible, Local est sélectionné ; sans fichier ou si la consultation échoue, YouTube est sélectionné. Pendant la consultation, aucun lecteur YouTube transitoire n'est monté et aucun mode n'est faussement déclaré actif. Note et transcription restent utilisables.
- [ ] **Sélection sans média** : depuis YouTube, cliquer Local ou l'icône de téléchargement à sa droite sans fichier ouvre la même modale de téléchargement. Annuler ou fermer ne lance rien et ne modifie ni le mode, ni la lecture, ni la position.
- [ ] **Bascule** : pendant la lecture, passer de YouTube à Local puis revenir. L'ancienne instance s'arrête, la position admissible est approximativement transférée et la nouvelle instance ne démarre pas automatiquement. Une première ouverture ne lance jamais la vidéo.
- [ ] **Lecture réelle** : en Local et dans l'iframe YouTube, vérifier lecture/pause, audio, seek vers le début, le milieu et la fin, commandes natives et plein écran. Observer les erreurs de console/réseau si un comportement paraît anormal.
- [ ] **Navigation temporelle** : activer des timestamps de transcription et des références depuis la note en Lecture et en Édition (Ctrl-clic et Mod-Entrée). Vérifier la navigation du lecteur actif, le refus d'une identité vidéo/source non admissible et l'absence de commande différée après un refus.
- [ ] **Annotations** : utiliser `+ Temps` et `+ Capture` sur une position admissible, y compris lecteur masqué en pause. Vérifier qu'une position non confirmée (chargement, seek local, YouTube préparé, erreur) est refusée sans écriture trompeuse.
- [ ] **État de la note** : pendant les bascules, les masquages et les changements d'onglet Note/Informations, conserver sélection, focus utile, historique Undo/Redo, défilement et autosauvegarde. Une simple bascule ne déclenche pas de sauvegarde.
- [ ] **Masquage** : masquer un lecteur en cours de lecture le met en pause ; le réafficher ne relance pas la lecture. Sur desktop, l'espace libéré profite à la transcription.

## 2. Téléchargement et suppression — scénarios ciblés

- [ ] **Confirmation** : annulation/Échap sans POST ; double confirmation ou clics rapprochés sans téléchargement concurrent. Pendant une acquisition, l'état reste consultable et la fin du téléchargement ne change pas le lecteur sélectionné.
- [ ] **Retour d'état** : spinner consultable pendant la demande ou l'activité serveur ; après succès confirmé, coche verte pendant **5 s** puis disparition de la commande ; après échec confirmé d'une activité suivie, croix rouge pendant **5 s** puis retour à l'icône et accès au réessai explicite. Avec un fichier déjà disponible, la commande est absente. Après rechargement, un ancien résultat n'est pas réaffiché ; une activité encore présente sur le serveur est retrouvée. Une erreur de consultation, de suppression ou de décodage ne produit pas de croix.
- [ ] **Réseau incertain** : en cas de coupure ou de réponse perdue, ne pas annoncer un succès non confirmé et ne pas lancer automatiquement un second POST. Une relecture confirmant le fichier disponible après un POST perdu peut afficher la coche ; un ancien état échoué sans activité observée ne produit pas de croix. Les erreurs pertinentes restent consultables.
- [ ] **Suppression en Local** : annuler ne change rien. Confirmer arrête et décharge la vidéo avant la requête ; après succès, Local reste sélectionné et vide, la modale permet de télécharger à nouveau et notes, transcriptions et PNG restent conservés. Après rafraîchissement, le choix initial redevient YouTube en l'absence de fichier.
- [ ] **Suppression depuis YouTube** : ne pas interrompre l'iframe. Si le fichier enregistré est indisponible, la gestion de cet état reste accessible.
- [ ] **Concurrence, si concernée** : depuis deux onglets, tester un transfert actif, un refus de suppression et le devenir d'une requête Range lorsque le média est supprimé entre deux transferts. Aucun effacement forcé ni réessai implicite.
- [ ] **Fichier non décodable ou lecture interrompue** : rester en mode Local, afficher une erreur et permettre un réessai ou un retour manuel vers YouTube, sans conversion, suppression ou reclassement implicite du téléchargement.

## 3. Position, navigation YouTube et transferts — scénarios ciblés

- [ ] **Départ préparé** : Local vers 0:40 → YouTube préparé → Local sans lecture : revenir approximativement à 0:40, en pause. Un YouTube `cued` ne fournit pas de temps annotable.
- [ ] **Nouvelle navigation** : depuis YouTube préparé, activer une référence vers 1:20 ; le départ précédent est abandonné. Une navigation acceptée depuis non démarré, `cued` ou terminé demande la lecture ; depuis une pause, elle conserve la pause.
- [ ] **Temps confirmé** : après une lecture effective sur YouTube, transférer le temps annoncé par le lecteur et non l'ancien départ préparé. Après un seek, `+ Temps` et `+ Capture` lisent la valeur annoncée dans un état admissible, même légèrement différente de la cible. Ne pas exiger une correspondance exacte à l'image YouTube.
- [ ] **Position incertaine** : lors d'une initialisation, d'un buffering, d'un seek local en cours, d'un changement rapide de mode ou d'une erreur, ne jamais réutiliser une ancienne cible devenue incertaine. Un transfert impossible est signalé ; aucune navigation précédemment refusée n'est rejouée.
- [ ] **Bornes et identité** : sur un transfert Local, borner une position préparée à la durée connue ; refuser une navigation explicite hors durée. Après suppression/rechargement du média, changement de vidéo/source ou rafraîchissement, ne pas réutiliser de préparation issue de l'ancienne session.
- [ ] **Autoplay bloqué, si reproductible** : si l'iframe émet `onAutoplayBlocked`, afficher une indication non fatale invitant à démarrer manuellement, puis l'effacer quand la lecture commence. L'absence de cet événement ne constitue pas un échec du test.

## 4. Affichage actuel et accessibilité — scénarios ciblés

- [ ] **Surfaces vidéo** : à largeurs desktop et mobile, YouTube et Local occupent une surface commune au format 16:9, à l'exception du minimum de **200 px** sur très petit mobile. Une vidéo 4:3 ou portrait conserve son image sans déformation ni recadrage imposé par Local (`object-fit: contain`).
- [ ] **Workspace desktop (à partir de 1100 px)** : Lecteur et Transcription forment visuellement un cadre droit jointif, mais restent des composants distincts. Le texte de transcription conserve au moins **12rem** de hauteur utile hors commandes/messages ; les contenus longs n'agrandissent pas indéfiniment le workspace.
- [ ] **Workspace mobile et fenêtre basse** : à 1099, 375 et 320 px, l'ordre Lecteur → Note → Transcription, le défilement de page et l'absence de débordement horizontal sont préservés. Sur petite hauteur ou avec zoom, la page peut défiler au lieu d'écraser les panneaux.
- [ ] **Sélecteur et retours visuels** : en clair/sombre, sur desktop et à 375/320 px, vérifier les seuls libellés YouTube/Local, le fond commun et le segment actif distinct. Les commandes du lecteur et de transcription restent alignées, avec des cibles proches de 40 px et sans débordement. Les changements d'icône ne déplacent pas leur barre ; la disparition du téléchargement ne déplace pas le sélecteur. Avec mouvement réduit, transitions du sélecteur et animations des spinners sont désactivées.
- [ ] **Focus du téléchargement vidéo** : parcourir YouTube → Local → téléchargement → Informations → masquage au clavier. Échap depuis la modale revient au déclencheur. Si la commande disparaît avec le focus, revenir à Local ; si elle disparaît pendant que la modale est ouverte, Fermer/Échap revient à Local. Une disparition pendant l'édition de note ne lui vole pas le focus.
- [ ] **Commandes et popovers** : sélecteur YouTube/Local, Informations, Chapitres, masquage et actions de conservation restent accessibles au clavier et dans les deux thèmes. Échap, fermeture, clic extérieur et restitution du focus fonctionnent ; les popovers ne sont pas rognés par le lecteur.
- [ ] **Messages et états atypiques** : absence de média, erreur de lecture, transfert impossible, lecteur masqué et chargement ne doivent ni masquer les actions utiles ni faire chevaucher les panneaux. Les notifications informatives restent près du lecteur.
- [ ] **Note/Informations** : lors d'un long document, d'une capture en cours ou d'une erreur de sauvegarde, les onglets conservent l'état de l'éditeur et les actions de résolution restent accessibles.

## 5. Acquisition de transcription — scénarios ciblés

- [ ] **Lecture locale** : ouvrir avec puis sans transcription enregistrée. Aucun POST ni retour de succès/échec d'acquisition ; icône d'actualisation avec contenu, de téléchargement sans contenu. Une erreur de lecture locale reste distincte d'un échec d'acquisition.
- [ ] **Résultat confirmé** : récupérer puis actualiser explicitement. Spinner pendant l'opération, coche verte **5 s** après réponse POST valide ; provoquer un échec serveur confirmé pour vérifier la croix rouge **5 s**. Ensuite, retrouver l'icône correspondant au contenu réel. L'ancien texte reste consultable pendant l'actualisation et après son échec ; le message d'erreur et les reprises restent accessibles après la croix. Vérifier nom accessible, infobulle d'état/date et annonce de succès.
- [ ] **Réponse incertaine** : interrompre la réponse du POST et laisser sa vérification locale se terminer. Même si un contenu est retrouvé, aucune coche ni croix ; l'actualisation reste non confirmée, sans second POST automatique. Vérifier aussi l'absence de contenu retrouvé ou l'échec de cette lecture : diagnostic et reprises explicites restent accessibles.
- [ ] **Nouvelle action et ancienne fiche** : relancer explicitement pendant les 5 s retire le retour précédent et suit uniquement la nouvelle acquisition. Changer de fiche pendant une opération, puis revenir : aucune réponse tardive ni ancien résultat ne doit apparaître sur la nouvelle fiche. Contrôler recherche, navigation temporelle, citation et défilement selon les usages habituels. Les seuls retours visuels ne commandent pas le lecteur et ne perturbent pas la session Note.

## 6. Reprise entre sessions et appareils — scénarios ciblés

- [ ] **Initialisation** : enregistrer une lecture, fermer puis rouvrir en Local et YouTube ; départ
  retrouvé sans autoplay. Vérifier le départ préparé YouTube, sans exiger une image arrêtée exacte.
  Avec GET lent ou en échec, vérifier le repli après deux secondes et l'absence de déplacement tardif.
- [ ] **Qualification** : regarder moins de cinq secondes puis fermer, recommencer avec six secondes
  puis pause, et vérifier la sauvegarde. Tester vitesses ×0,5 et ×2, pause et buffering entre deux
  portions de lecture. Un seek en pause, des seeks répétés ou une pause avant cinq secondes après
  seek doivent préserver l'ancien point.
- [ ] **Bascule** : transférer une qualification incomplète entre modes, puis compléter la lecture ;
  ne pas sauvegarder le seul temps préparé. Tester transfert incertain, fichier plus court, suppression
  et réacquisition du média. Vérifier note, Undo/Redo, captures et annotations inchangés.
- [ ] **Interrupteur** : désactiver, explorer et atteindre la fin sans modifier le point ; basculer
  de mode puis réactiver sans déplacement. Vérifier cinq nouvelles secondes et le défaut activé
  à la prochaine ouverture, au clavier, en clair/sombre et à 320/375 px.
- [ ] **Fin** : atteindre naturellement la marge puis la fin ; rouvrir au début. Un seek direct
  à la fin ne doit pas effacer le point. Une reprise à moins de cinq secondes du terme peut le
  supprimer après avance réelle et fin naturelle. Tester durée inconnue et vidéo très courte.
- [ ] **Réseau et accès** : perdre une réponse PUT, retarder les écritures, désactiver avec un PUT
  en vol, verrouiller puis reconnecter. Pas de réessai aveugle, de déplacement ou de blocage de note.
  Un envoi déjà parti peut aboutir ; les rares courses de sortie sont acceptées.
- [ ] **Appareils et cycle de vie** : deux sessions authentifiées retrouvent le même point après
  réouverture ; une fiche ouverte ne suit pas les écritures distantes. Tester onglet en arrière-plan,
  suspension/reprise du navigateur, navigation SPA, fermeture mobile et arrêt brutal ; consigner
  les pertes éventuelles sans annoncer de garantie de sauvegarde finale.
- [ ] **YouTube réel** : éprouver petits et grands seeks natifs, touches clavier, vitesse et buffering
  dans Brave Windows ; relever les discontinuités non détectées. Les tests avec double ne valident
  pas cette détection dans l'iframe réelle.

## Limites de validation

- Le fonctionnement de `ffprobe`/`ffmpeg` ne prouve pas que Brave sache décoder les mêmes pistes. Une requête HTTP Range réussie ne prouve pas non plus le décodage audio/vidéo.
- Une capture extraite par ffmpeg peut différer de l'image effectivement affichée dans l'iframe YouTube, même à des timestamps proches.
- Les tests automatisés vérifient de nombreux contrats de code, mais les comportements réels de l'iframe, du navigateur, des codecs et du plein écran nécessitent des vérifications sur les environnements concernés.
- Ne pas transformer une recette non exécutée en validation acquise. Reporter dans la PR le navigateur, les médias utilisés, les cas effectivement testés et les éventuelles limites.

## Mise en forme contextuelle de la note

- [ ] Sélectionner à la souris, au clavier et en sens inverse, y compris une ligne repliée et plusieurs
  lignes. Appliquer puis retirer Gras/Italique/Code ; vérifier le texte copié, la sélection utile, Undo/Redo,
  la resélection du même passage et la sauvegarde habituelle. Ouvrir/fermer les surfaces sans écriture.
- [ ] Parcourir Texte, H1–H6 et le formulaire de lien avec Tab, flèches, Entrée/Espace et Échap.
  Vérifier les noms, le focus visible, les motifs de refus et le clic extérieur sans retour forcé du focus.
  Essayer une destination contenant parenthèses, espaces et chevrons ; annuler puis confirmer.
- [ ] Sélectionner une référence temporelle compacte : inline est refusé ; changer seulement le niveau du
  titre conserve son URI et Ctrl/Cmd+clic ou Ctrl/Cmd+Entrée. Basculer Note/Informations, Édition/Lecture,
  thème et disposition sans perdre sélection, historique ou conflit.
- [ ] Commencer une capture, ouvrir le formulaire puis laisser l'acceptation insérer l'asset : la cible est
  explicitement invalidée. Vérifier qu'une confirmation de sauvegarde seule ne l'invalide pas et qu'un
  remplacement par la version serveur ferme l'ancien formulaire sans insertion tardive.
- [ ] Dans une note longue, vérifier les bords, le défilement du panneau et de la page, les fenêtres basses,
  320/375 px et les deux thèmes : aucun débordement, ancrage visible, H6 et confirmation accessibles.
- [ ] Sur **iOS/Safari réel** et **Android/Chrome réel**, sélectionner puis ajuster les poignées, utiliser le
  menu natif Copier/Coller, ouvrir le formulaire avec le clavier virtuel et changer l'orientation. Vérifier
  que la barre attend la stabilisation, ne recouvre pas les poignées et conserve une sélection exploitable.
  Consigner séparément cette recette : une émulation mobile ne la remplace pas.

## Chapitres et note

- [ ] Importer une vidéo chapitrée, par exemple `UF8uR6Z6KLc`, et une vidéo dont l'extraction
  ne fournit pas de chapitres. Ouvrir Chapitres en Lecture puis en Édition. Pour une ancienne source
  en `unchecked`, lancer la recherche explicitement. Provoquer un échec de mise à jour et vérifier
  que la liste précédente reste consultable.
- [ ] Dans un brouillon, placer le curseur au milieu du texte ou sélectionner un mot. Ouvrir
  Chapitres au clavier, naviguer vers B, puis insérer C avec son bouton horloge. Vérifier la position
  du lecteur sur B, l'URI exacte de C et le texte voisin, la fermeture du popover et le focus dans
  l'éditeur. Une annulation restaure le brouillon. Refaire en YouTube réel, en Local avec un fichier
  réellement lisible, puis à 320 ou 375 px de large au clavier.
- [ ] En pause et avec le suivi désactivé, vérifier le chapitre actif à un début partagé, dans un
  trou et lors d'une bascule qui rend le temps indisponible. Tester Échap, le clic dans l'iframe,
  le défilement d'une longue liste et l'insertion groupée. Sans emplacement choisi dans une note
  non vide, le popover reste ouvert et le refus explique comment choisir l'emplacement.
- [ ] Modifier le libellé d'une référence insérée, actualiser la source après un changement de
  chapitre puis recharger la note. Comparer le Markdown et l'URI avant et après l'actualisation.
  Activer la référence depuis Lecture. Consigner séparément les résultats des lecteurs simulés,
  de l'iframe YouTube réelle et du fichier Local réel.
