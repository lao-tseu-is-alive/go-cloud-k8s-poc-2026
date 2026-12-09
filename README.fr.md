# go-cloud-k8s-poc-2026 — POC Goéland

Version actuelle : **v0.32.0**, POC avant la version 1.0. [English version](README.md).

Goéland est le système de gestion des affaires d'une commune suisse : permis de construire,
demandes, plaintes et toute autre affaire que l'administration suit, avec ses documents, les
personnes et entreprises concernées, les parcelles et bâtiments en jeu, et les décisions prises.
Ce POC en reconstruit le cœur sur un modèle propre et durable :

> un graphe de **sujets** métier durables, reliés par des **relations typées**, animé par un
> historique chronologique, protégé par des droits, et rendu digne de confiance par
> l'**auditabilité**.

Ce n'est pas une copie de l'application actuelle : il montre ce que pourrait être un cœur moderne,
et il se mesure à une spécification écrite ([v2](requirements/goeland_poc_domain_model_agent_v2.md) ;
ce qui est construit par rapport à elle : [état de l'implémentation](requirements/IMPLEMENTATION_STATUS.md)).
La documentation détaillée est en anglais.

## Ce qu'il fait

- **Les affaires, de l'ouverture à l'archivage.** Une affaire a une référence, un statut, un suivi
  d'entrées datées, des tâches, des circulations pour avis, des documents et des personnes,
  entreprises et lieux liés ; sa clôture calcule sa durée de conservation, puis l'archiviste et
  l'unité propriétaire décident de son versement aux archives ou de sa destruction
  ([fonctionnalités](docs/FEATURES.md), [conservation](docs/RETENTION.md)).
- **Des documents qui font foi.** Chaque version est conservée, son contenu est identifié par son
  empreinte SHA-256 et peut être revérifié à tout moment ; une version finale ne change plus
  ([domaines](docs/DOMAINS.md)).
- **Les citoyens suivent leurs demandes.** Un portail montre au requérant uniquement ce qu'un
  employé a partagé avec lui, reçoit ses réponses et pièces jointes, et lui permet de déposer une
  nouvelle demande ([fonctionnalités](docs/FEATURES.md)).
- **Un assistant IA qui propose, sans jamais décider.** Dans la démo, un agent connecté par le
  Model Context Protocol rédige des brouillons de suivi et propose des tâches ou des liens ; une
  personne accepte ou refuse chaque proposition, et la trace dit qui a fait quoi
  ([démo](docs/DEMO.md)).
- **Trois langues.** L'interface parle français, allemand et anglais, et la démo peut être générée
  dans chacune ([démo](docs/DEMO.md#languages)).

## Pourquoi on peut lui faire confiance

- **Chaque modification est auditée, dans la même transaction.** Qui a changé quoi, quand,
  pourquoi, avec les valeurs avant et après ; la base de données elle-même refuse de réécrire
  l'audit, même au rôle de l'application ([architecture](docs/ARCHITECTURE.md),
  [modèle de sécurité](docs/SECURITY_MODEL.md)).
- **Chaque consultation est journalisée.** Ouvrir une fiche, télécharger un fichier ou exporter une
  affaire laisse une trace, visible sur la page de la fiche
  ([modèle de sécurité](docs/SECURITY_MODEL.md)).
- **Des droits par fiche, vérifiés à chaque appel.** Autorisations par personne, groupe ou unité,
  fiches confidentielles et rôles applicatifs ; les listes ne montrent jamais ce que l'appelant ne
  peut pas lire. Chacune des 154 opérations de l'API est classée, et un test vérifie qu'un simple
  lecteur se voit refuser toute modification qui demande plus que la lecture, hormis la création
  d'une nouvelle fiche (`cmd/goeland-server/authz_matrix_test.go` ; trois cas sont testés dans
  `pkg/integration`).
- **Rien ne se perd en silence.** Les fiches ne sont jamais effacées, seulement marquées ; dans
  l'interface, deux personnes qui modifient la même fiche n'écrasent jamais le travail de l'autre ;
  une destruction ne passe que par une décision de conservation approuvée, et reste désactivée tant
  qu'un déploiement ne l'active pas ([conservation](docs/RETENTION.md)).
- **Un seul contrôle qualité, partout.** Le même `make release-check` tourne en local et en CI :
  tests sur une vraie base PostgreSQL/PostGIS, scénario de bout en bout de la spécification,
  recherche des vulnérabilités atteignables par le code (govulncheck), et contrôles qui gardent
  cette documentation vraie ([développement](docs/DEVELOPMENT.md),
  [contrat de documentation](docs/DOCUMENTATION.md)) ; chaque image publiée est analysée par Trivy
  et n'est jamais publiée avec une faille haute ou critique corrigeable.

## Comment il est construit

Serveur Go avec une API définie d'abord par son contrat (Protocol Buffers, servie en REST/JSON et
en gRPC/Connect), PostgreSQL avec PostGIS, et une interface Vue 3 + Vuetify 4 intégrée au même
binaire, déployé comme une seule image de conteneur ou un seul service systemd à côté de la base de
données (et, en production, du service d'authentification) ([architecture](docs/ARCHITECTURE.md),
[API](docs/API.md), [mise en production](docs/PRODUCTION_READINESS.md)).

## L'essayer

- **La démo** est une commune fictive avec ses employés, ses affaires et ses citoyens, qu'un serveur
  peut régénérer chaque nuit : `scripts/demo_seed.sh -e .env_demo_small_fr`, puis
  `scripts/demo_seed.sh -s -e .env_demo_small_fr` ([démo](docs/DEMO.md),
  [ce qu'elle contient](docs/DEMO_SCRIPT.md)).
- **Depuis les sources :** `cp .env_sample .env`, puis `make run`, et ouvrir
  <http://127.0.0.1:8080/> ([développement](docs/DEVELOPMENT.md)).

## État et suite

Le POC couvre le cœur, les documents, les acteurs, les affaires, les objets, le suivi, les unités
organisationnelles, les tâches, les circulations, les droits, les exports, la conservation, les
propositions de l'IA et le portail citoyen. Viennent ensuite les notifications ; un moteur de
recherche et des workflows sont prévus. L'ordre et l'état de chaque tâche sont dans la
[feuille de route](docs/ROADMAP.md), les versions dans le [journal des changements](CHANGELOG.md),
et les limites connues dans la [mise en production](docs/PRODUCTION_READINESS.md).

**Toute la documentation, par sujet : [docs/README.md](docs/README.md).**
