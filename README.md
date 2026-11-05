# lory

**lory** is a custom Wiki application built for managing and exploring **lore** (world-building, character backstories, timelines, and world descriptions), created mainly for fictional and fantasy universes.

It's designed to be self-hosted with all data stored in a local PostgreSQL database.

## How to run:

1. Clone the repository:

```bash
git clone https://gitlab.com/denis1836/lory.git
```

2. Run the db creation script:
```bash
cd db
sudo ./db_manager.sh
```

3. Create a db user:
```bash
    sudo ./db_manager.sh --user add -u lory_db_user -p
```

4. Configure the environment variables:
```bash
cp .env.example .env
```
Fill in the `.env` file:
```env
# db
DB_USER=lory_db_user
DB_PASS=# password
DB_HOST=localhost
DB_PORT=5432
DB_NAME=lory_db

# site
PORT=3000

# security
JWT_SECRET=# super secret jwt key

# smtp
SMTP_PASS=# super secret smtp key
```

5. Build and run the API:
```bash
make build
./lory
```

6. Open [http://localhost:3000/](http://localhost:3000/) in your browser.

