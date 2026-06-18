# Test for MQTT Server

### Start
```bash
docker compose up -d
```

### Stop

```bash
docker compose down
```

### Restart

```bash
docker compose down
docker compose up -d
```

### Logs

```bash
docker compose logs -f mqtt
```

## Rebuild / pull latest image

```bash
docker compose pull
docker compose up -d
```