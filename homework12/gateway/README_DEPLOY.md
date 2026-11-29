# Публикация стенда на виртуальной машине

Минимум: Linux, 2 vCPU, 2 ГБ RAM, один публичный IP. Команды ниже — тот порядок, которым стенд поднимается из этого репозитория. На виртуальной машине их выполняет root.

Подключение:

```bash
ssh root@<VM_IP>
```

Пакеты, Docker и Make. Go нужен для `make migrate-up`: цель запускает Goose через `go run`.

```bash
sudo apt update && sudo apt -y upgrade
sudo apt -y install docker.io docker-compose-plugin make ca-certificates curl
curl -fsSL https://go.dev/dl/go1.26.0.linux-amd64.tar.gz -o /tmp/go.tgz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tgz
export PATH=$PATH:/usr/local/go/bin
```

Каталог и окружение:

```bash
git clone https://github.com/stud0000299683/go_netology.git cashapp
cd cashapp
cp .env.example .env
```

В `.env` оставьте `LEDGER_ADDR=ledger:50051` и `DATABASE_URL` с хостом `localhost`: Goose выполняется на виртуальной машине, а PostgreSQL слушает проброшенный порт. Пароль и имя базы должны совпадать с `POSTGRES_USER`, `POSTGRES_PASSWORD` и `POSTGRES_DB`.

Если включён UFW, снаружи нужен только HTTP Gateway. SSH не закрывайте.

```bash
sudo ufw allow OpenSSH
sudo ufw allow 8080/tcp
sudo ufw --force enable
```

Миграции и сервисы. `make migrate-up` сам поднимает `db` и ждёт готовности. `make compose-up` собирает образы и запускает `db`, `redis`, `ledger` и `gateway`.

```bash
make migrate-up
make compose-up
docker compose ps
```

Проверка с другой машины:

```bash
curl http://<VM_IP>:8080/ping
curl http://<VM_IP>:8080/api/transactions
```

`ping` отвечает `pong`. Список транзакций — `200` и JSON-массив. Порт `50051` в Compose наружу не проброшен: Gateway ходит в Ledger по имени `ledger` внутри сети Docker.
