# dmon - Distant Monitor

Un outil en Go pour afficher des logs en temps réel sur plusieurs serveurs distants simultanément.

## Fonctionnalités

- Connexion SSH à plusieurs serveurs (avec authentification par clé)
- Affichage en temps réel des logs via journalctl (systemd) ou fichiers spécifiques
- Configuration persistante dans `~/.config/dmon/config.yaml`
- Gestion simple des serveurs via CLI (add/remove/list)
- Agrégation des logs de tous les serveurs configurés

## Structure du projet

```
dmon/
├── cmd/
│   └── dmon/             # Point d'entrée de l'application
│       └── main.go
├── internal/
│   ├── config/           # Gestion de la configuration
│   ├── logger/           # Affichage et formatage des logs
│   └── server/           # Connexion et gestion des serveurs
├── pkg/
│   └── tail/             # Logique de tail des fichiers distants
├── config.yaml.example   # Exemple de fichier de configuration
├── go.mod
└── README.md
```

## Installation

```bash
go build -o dmon ./cmd/dmon
# Optionnel: copier dans le PATH
sudo cp dmon /usr/local/bin/
```

## Utilisation

### Ajouter un serveur

Par défaut, dmon surveillera les logs systemd (journalctl) :

```bash
dmon add server01
```

Pour surveiller des fichiers de logs spécifiques :

```bash
dmon add server02 /var/log/nginx/access.log /var/log/nginx/error.log
dmon add db-server /var/log/postgresql/postgresql.log
```

### Lister les serveurs configurés

```bash
dmon list
```

### Afficher les logs en temps réel

```bash
dmon
```

Cette commande affichera les logs de tous les serveurs configurés simultanément, avec le nom du serveur en préfixe.

### Supprimer un serveur

```bash
dmon remove server01
```

## Configuration

La configuration est stockée dans `~/.config/dmon/config.yaml`. Vous pouvez aussi éditer ce fichier directement :

```yaml
servers:
  - name: server01
    host: server01
    port: 22
    user: youruser
    log_files: []  # Vide = journalctl

  - name: server02
    host: server02
    port: 22
    user: youruser
    log_files:
      - /var/log/nginx/access.log
      - /var/log/nginx/error.log
```

## Prérequis

- Go 1.21 ou supérieur
- Accès SSH aux serveurs distants avec authentification par clé
- Clés SSH configurées (par défaut `~/.ssh/id_rsa`)

## Fonctionnalités implémentées

- [x] Connexion SSH avec authentification par clé
- [x] Tail des logs systemd (journalctl)
- [x] Tail de fichiers de logs spécifiques
- [x] Agrégation multi-serveurs en temps réel
- [x] Gestion de la configuration (add/remove/list)

## Prochaines améliorations possibles

- [ ] Coloration des logs par serveur
- [ ] Filtrage des logs par pattern
- [ ] Interface TUI (Terminal User Interface) interactive
- [ ] Support de l'authentification par mot de passe
- [ ] Reconnexion automatique en cas de perte de connexion
- [ ] Export des logs vers un fichier
