# Magyar Jogszabály MCP Szerver

**A Magyar Közlöny alternatívája a mesterséges intelligencia korában.**

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)

Keresd meg **74 496 magyar jogszabály** rendelkezéseit — a Ptk.-tól és az Mt.-től a GDPR végrehajtási törvényéig és a Btk.-ig — közvetlenül a Claude-ban, a Cursorban vagy bármely MCP-kompatibilis kliensben.

Ha jogtechnológiai megoldásokat fejlesztesz, megfelelőségi eszközöket készítesz vagy magyar jogi kutatást végzel, megbízható referencia-adatbázisként használhatod.

Az [Ansvar Systems](https://ansvar.eu) Hungarian Law MCP-szerverére épül, és magyar hivatkozás-feldolgozóval, uniós megfeleltetésekkel, valamint KKV-k számára készült jogi skillrendszerrel egészül ki.

---

## Gyors indulás

### Futtatás saját LAN-on Docker Compose használatával

A szerver helyi hálózaton való futtatásra készült: nincs nyilvános végpont, és nincs szükség routeres porttovábbításra. Alapértelmezés szerint az MCP-végpont nem használ külön alkalmazásszintű hitelesítést; a hozzáférést az OpenMediaVault tűzfala korlátozza a helyi hálózatra.

Indítsd el a szolgáltatást:

```bash
docker compose pull
docker compose up -d
docker compose ps
```

A szolgáltatás MCP-végpontja a helyi hálózaton:

```text
http://openmediavault.local:3000/mcp
```

A Docker-konténerkép az adatbázist is tartalmazza. Ha új GHCR-konténerképet szeretnél használni, futtasd újra a `docker compose pull && docker compose up -d` parancsot. A hostgép tűzfalán a 3000-es portot csak a LAN felől engedélyezd.

A szerver közvetlenül a konténerképben lévő adatbázist olvassa, így a frissítéssel mindig az új jogszabályokat kapod. A korábbi verziók a `/data` kötetbe másolták az adatbázist (2,4 GB). Ezt a másolatot a konténer az első indításkor törli, a kötet többi fájlját nem bántja. A régi `docker-compose.yml` is működik: a `HUNGARIAN_LAW_DB_PATH: "/data/database.db"` beállítás a konténerkép adatbázisát jelenti. A kötetre csak a kérdésnaplóhoz van szükség.

Saját adatbázist a `HUNGARIAN_LAW_DB_PATH` változóval adhatsz meg, például `/data/sajat.db`. A `/data/database.db` nevet ne használd erre. A konténer a saját fájlt nem módosítja, ezért annak olvashatónak kell lennie az `mcp` felhasználó számára. Ha a fájl nem létezik, vagy van mellette egy azonos nevű, `.sha256` végződésű fájl, a szerver a konténerkép adatbázisát használja, és ezt a naplóban jelzi.

### MCP-kliensek konfigurálása

A Docker Compose használatával futó szerverhez az alábbi Streamable HTTP-végponton csatlakozhatsz.

**Pi és más JSON-alapú konfigurációt használó kliensek** — `~/.config/mcp/mcp.json`:

```json
{
  "mcpServers": {
    "magyar-jogszabaly": {
      "url": "http://openmediavault.local:3000/mcp"
    }
  }
}
```

Az `openmediavault.local` helyére a szervert futtató gép hostnevét vagy IP-címét írd.

**Claude Code:**

```bash
claude mcp add --transport http --scope user magyar-jogszabaly http://openmediavault.local:3000/mcp
```

A `--scope user` a beállítást felhasználói szinten menti; hagyd el, ha csak az aktuális projekthez szeretnéd hozzáadni.

---

## Példakérdések

A csatlakozás után természetes nyelven is felteheted a kérdéseidet:

- *"Keresés 'adatvédelem' — milyen kötelezettségeket állapít meg a GDPR végrehajtási törvény?"*
- *"Hatályban van-e a Büntető Törvénykönyv 370. §-a?"*
- *"Hány nap szabadság jár egy 42 éves munkavállalónak?"*
- *"Melyik uniós irányelvet ültette át a Ptk. fogyasztóvédelmi fejezete?"*
- *"Ellenőrizd a hivatkozást: 2012. évi I. törvény 116. §"*
- *"Milyen engedély kell kávézó nyitásához?"*
- *"A partnerem 3 hónapja nem fizet, mit tegyek?"*

### Keresési tippek

A teljes szövegű keresés a **magyar nyelvű** jogszabályi szövegen fut, helyben,
nyelvi modell és internetkapcsolat nélkül:

- **Teljes kérdéssel és kulcsszavakkal** is kereshetsz. A ragozott alakok megtalálják
  egymást (`felmondásról` → `felmondási`), a kérdőszavak kimaradnak a keresésből.
- A **törvény kifejezései** adják a legjobb találatot (`rendkívüli munkaidő`), de a gyakori
  hétköznapi szavak (`túlóra`, `webshop`) a jogi megfelelőjükre is keresnek.
- Ha tudod, melyik jogszabályról van szó, add meg a `document_id` mezőben.
- Alapesetben a nem hatályon kívül helyezett jogszabályok között keres; a hatályon kívül
  helyezettekhez `status: "repealed"` kell.
- Az uniós jogi aktusok címei **angolul** vannak tárolva — az `search_eu_implementations`
  keresőben angolul érdemes keresni.
- A `search_legislation` támogatja a `AND` / `OR` / `NOT` logikai operátorokat és a
  szóvégi `*` prefix-keresést is; ezek és az idézőjeles kifejezések a szavak pontos
  alakját keresik.

---

## Az adatbázis tartalma

| Kategória | Darabszám | Részletek |
| ----------- | ------ | ----------- |
| **Jogszabályok** | 74 496 | Az njt.hu-ról származó teljes magyar joganyag |
| **Rendelkezések** | 1 168 775 | FTS5-alapú teljes szövegű keresés |
| **Fogalom-definíciók** | 26 428 | A szabályozási fogalmak kinyert definíciói |
| **Uniós kereszthivatkozások** | 449 | Irányelvek és rendeletek magyar jogszabályokhoz kapcsolva |
| **Adatbázis mérete** | 2,0 GB | Optimalizált SQLite-adatbázis |
| **Frissítés** | Napi ellenőrzés | Az új adatok új konténerképpel jelennek meg |

**Csak ellenőrzött adatok** — a hivatkozások mind az njt.hu és a Magyar Közlöny hivatalos forrásaira mutatnak. A jogszabályszövegeket nem LLM generálja.

---

## Elérhető eszközök (13)

### Alapvető jogi kutatási eszközök (8)

| Eszköz | Leírás |
| -------- | -------- |
| `search_legislation` | FTS5-alapú teljes szövegű keresés 1 168 775 rendelkezésben, BM25 szerinti rangsorolással |
| `get_provision` | Konkrét rendelkezés lekérése a jogszabály azonosítója és a szakaszszám alapján |
| `validate_citation` | Hivatkozás ellenőrzése az adatbázisban; a magyar formátumokat is támogatja (`"2012. évi I. törvény 116. §"`) |
| `build_legal_stance` | Több jogszabály hivatkozásainak összesítése egy jogi témához |
| `format_citation` | Hivatkozások formázása a magyar jogi gyakorlat szerint (teljes és pinpoint hivatkozás) |
| `check_currency` | A jogszabály hatályának ellenőrzése (hatályos, módosított vagy hatályon kívül helyezett) |
| `list_sources` | Az elérhető jogszabályok listázása metaadatokkal |
| `about` | Szerverinformációk és adatbázis-statisztikák |

### Uniós jogi eszközök (5)

| Eszköz | Leírás |
| -------- | -------- |
| `get_eu_basis` | Az adott magyar jogszabály alapjául szolgáló uniós irányelvek és rendeletek lekérése |
| `get_hungarian_implementations` | Egy adott uniós jogi aktushoz kapcsolódó magyar végrehajtási jogszabályok keresése |
| `search_eu_implementations` | Uniós dokumentumok keresése a magyar átültetési vagy végrehajtási számuk alapján |
| `get_provision_eu_basis` | Egy konkrét rendelkezéshez kapcsolódó uniós jogi hivatkozások lekérése |
| `validate_eu_compliance` | A magyar jogszabályok uniós irányelvekkel való megfelelőségének ellenőrzése |

---

## KKV-k jogi skillkönyvtára

A [`skills/`](./skills) mappa 11 skillt tartalmaz, amelyek a magyar KKV-k leggyakoribb jogi kérdéseire adnak gyakorlati iránymutatást. A **[KKV Jogi Csapat](https://github.com/gergototh1/kkv-jogi-plugin)** skillrendszerén alapulnak, ehhez a szerverhez igazítva és javítva.

### Skillek telepítése

A telepítéshez Node.js szükséges. A parancs a [`skills`](https://github.com/vercel-labs/skills) CLI-vel az összes skillt telepíti az aktuális projektbe:

```bash
npx skills add ryzen3100/magyar-jogszabaly-mcp --skill '*'
```

Hasznos kapcsolók:

```bash
# telepítés felhasználói szinten, minden projekthez, Claude Code-hoz
npx skills add ryzen3100/magyar-jogszabaly-mcp --skill '*' --global --agent claude-code

# az elérhető skillek listázása telepítés nélkül
npx skills add ryzen3100/magyar-jogszabaly-mcp --list

# a telepített skillek frissítése
npx skills update
```

Egyszerre telepítsd mind a 11 skillt: a szakterületi skillek a `kkv-jogi-router` közös segédfájljait használják. A skillekhez a `magyar-jogszabaly` MCP-szervernek is elérhetőnek kell lennie (lásd: [MCP-kliensek konfigurálása](#mcp-kliensek-konfigurálása)).

### Hogyan működik

```
Felhasználó kérdése
  → kkv-jogi-router (a kérdés besorolása 10 szakterület egyikébe)
    → Szakterületi skill (pl. kkv-munkajog)
      → MCP-eszközök hívása (get_provision, check_currency, validate_citation)
        → Pontos jogszabályszöveg az adatbázisból
          → Strukturált válasz (kockázati szint, teendők és jogi nyilatkozat)
```

### Elérhető skillek

| Skill | Terület |
| ------- | --------- |
| **kkv-jogi-router** | Orchestrator — a kérdést automatikusan a megfelelő skillhez irányítja |
| **kkv-munkajog** | Munkaszerződés, felmondás, szabadság, túlóra és home office (Mt.) |
| **kkv-ado** | ÁFA, TAO, KIVA, KATA, számlázás és adóellenőrzés (Art. + ÁFA tv.) |
| **kkv-gdpr** | Adatkezelési tájékoztató, DPIA, adatvédelmi incidens és cookie-k (Infotv. + GDPR) |
| **kkv-szerzodes** | ÁSZF-ek ellenőrzése, kellékszavatosság, NDA-k és szabadúszói szerződések (Ptk.) |
| **kkv-cegjog** | Kft./Bt. alapítása, taggyűlés, törzstőke és EV→Kft. átmenet (Ctv.) |
| **kkv-fogyasztovedelmi** | Webshop, elállási jog, jótállás és online piacterek (Fgytv.) |
| **kkv-koveteleskezeles** | Fizetési meghagyásos eljárás, végrehajtás és késedelmi kamat (Fmhtv. + Vht.) |
| **kkv-szellemi-tulajdon** | Védjegy, szerzői jog, szoftverek szellemi tulajdona és domainviták (Szjt. + Vt.) |
| **kkv-ingatlan** | Székhelyszolgáltatás, bérleti szerződés, telephely (Ptk. + Ctv.) |
| **kkv-engedelyek** | Működési engedély, vendéglátás, NTAK, HACCP (Kertv.) |

---

## Adatforrások és az adatok frissessége

A tartalom hiteles magyar jogi forrásokból származik:

- **[njt.hu](https://njt.hu/)** — Nemzeti Jogszabálytár, a hivatalos, konszolidált magyar jogszabály-adatbázis
- **[Magyar Közlöny](https://magyarkozlony.hu/)** — a jogszabályok hivatalos kihirdetésének forrása
- **[EUR-Lex](https://eur-lex.europa.eu/)** — az Európai Unió hivatalos jogi adatbázisa (csak metaadatok)

---

## Fontos jogi nyilatkozatok

### Jogi tanácsadás

> **EZ AZ ESZKÖZ NEM NYÚJT JOGI TANÁCSADÁST**
>
> A jogszabályszövegek az njt.hu és a Magyar Közlöny hivatalos kiadványaiból származnak. Ennek ellenére:
>
> - Ez **kutatási eszköz**; nem helyettesíti a szakszerű jogi tanácsadást.
> - **A bírósági beadványokban használt kritikus hivatkozásokat ellenőrizd** az elsődleges forrásokban.
> - **Az uniós kereszthivatkozások** a magyar jogszabályszövegből származnak, és nem az EUR-Lex teljes szövegéből.
> - **Szakmai célú hivatkozás előtt mindig ellenőrizd** a jogszabály hatályosságát az njt.hu-n.

### Titoktartás

A lekérdezések az MCP-protokollon keresztül jutnak el a szerverhez. Bizalmas vagy ügyvédi titkot érintő ügyekben helyi telepítést használj.

---

## Fejlesztés

A szerver Go-ban íródott — futtatásához már nincs szükség Node.js-re. Az építéshez Go 1.26 vagy újabb verzió szükséges, és cgo nélkül fordul.

### Telepítés

```bash
git clone https://github.com/ryzen3100/magyar-jogszabaly-mcp
cd magyar-jogszabaly-mcp
go build ./cmd/hungarian-law-mcp
```

vagy a közzétett Go modulból (release címke megjelenése után):

```bash
go install github.com/ryzen3100/magyar-jogszabaly-mcp/v2/cmd/hungarian-law-mcp@latest
```

### Futtatás

```bash
hungarian-law-mcp                   # stdio MCP (alapértelmezett)
HOST=127.0.0.1 PORT=3000 hungarian-law-mcp serve   # Streamable HTTP a 3000-es porton
```

A `PORT` alapértelmezett értéke `3000`, a `HOST`-é `127.0.0.1` (loopback). Az adatbázis helye alapértelmezés szerint `data/database.db`, a futtatható állományhoz képest feloldva — mivel a `go run` ideiglenes könyvtárba fordít, fejlesztési futtatáshoz állítsd be a `HUNGARIAN_LAW_DB_PATH` környezeti változót, pl. `HUNGARIAN_LAW_DB_PATH=data/database.db go run ./cmd/hungarian-law-mcp`.

### Keresési napló (opcionális)

A szerver alapból nem naplózza a kérdéseket. Ha látni szeretnéd, mely kérdésekhez kell sok keresés, add meg a napló könyvtárát:

```bash
HUNGARIAN_LAW_QUERY_LOG_DIR=~/jogszabaly-naplo hungarian-law-mcp serve
go run ./tools/query-report ~/jogszabaly-naplo
```

A napló a teljes kérdéseket tartalmazza, a gépeden marad, és a 30 napnál régebbi fájlokat a szerver törli. Részletek: [PRIVACY.md](PRIVACY.md).

### Adatbázis-kezelés

```bash
go run ./cmd/build-db       # SQLite-adatbázis újraépítése a seed-fájlokból
```

### Az adatbázis biztonságos kézi frissítése

A szolgáltatás futás közben nem tölt le új adatokat az njt.hu-ról. A frissítést külön Git-ágon végezd, hogy a letöltött és feldolgozott adatokat át tudd tekinteni:

```bash
git switch -c data/update-YYYY-MM-DD
# a dátum a data/census.json "generated" mezőjének értéke
go run ./cmd/ingest -since YYYY-MM-DD
go run ./cmd/build-db

go vet ./...
go test ./...
go run ./cmd/check-updates
```

A `-since` csak a megadott nap óta hatályba lépett, módosult vagy hatályát vesztett jogszabályokat tölti le újra. Megszakadt futás a `-resume` kapcsolóval folytatható. A frissítés után a `generated` mezőbe a letöltés kezdőnapját írd.

Az `ingest` szkript a hivatalos `njt.hu` oldalról frissíti a seed-fájlokat. A `data/census.json` és a `sources.yml` fájlokat nem módosítja automatikusan; a frissítés eredménye alapján nézd át, és szükség esetén kézzel módosítsd őket:

```bash
git status --short
git diff -- data/seed data/census.json sources.yml
```

A `data/database.db` nem kerül be a Gitbe; a Docker-konténerkép a seed-fájlokból építi fel az adatbázist. Ha a változások rendben vannak:

```bash
git add data/seed data/census.json sources.yml
git commit -m "Update Hungarian legal database"
git push -u origin HEAD
```

A GHCR-konténerkép sikeres elkészítése és a smoke teszt lefutása után az OpenMediaVaultot futtató gépen frissítsd a szolgáltatást:

```bash
docker compose pull
docker compose up -d
docker compose ps
```

A `go run ./cmd/check-updates` a helyi adatbázis korát és rekordszámát ellenőrzi, és az `njt.hu` napi változáslistái alapján jelzi, ha az adatállomány elavult; magát a frissítést nem végzi el. Az adatbetöltést ne az éles konténer shelljéből és ne MCP-eszközön keresztül futtasd.

---

## Az Ansvar-fork módosításai

Ez a fork az [Ansvar Systems Hungarian Law MCP](https://github.com/Ansvar-Systems/Hungarian-law-mcp) szerverre épül, és a következő módosításokat tartalmazza:

- **Magyar hivatkozás-feldolgozó** — a `validate_citation("2012. évi I. törvény 116. §")` formátum felismerése
- **Ptk.-s, kettőspontos szakaszjelölés** — a `6:272. §` formátum kezelése
- **Magyar nyelvű, normalizált kimenet** — `"doc.title NNN. §"` formátum
- **Uniós megfeleltetési adatok** — 14 irányelv és rendelet (GDPR, Consumer Rights, ePrivacy, VAT stb.)
- **Adatbázis-lekérdezés a `format_citation` eszközben** — a teljes cím feloldása az adatbázisból
- **KKV-k jogi skillkönyvtára** — 11 KKV-jogi skill magyar kis- és középvállalkozások számára

---

## Licenc

Apache License 2.0. A részleteket lásd a [LICENSE](./LICENSE) fájlban. A `skills/` mappa tartalma MIT licencű ([skills/LICENSE](./skills/LICENSE)).

### Adatlicencek

- **Jogszabályok:** Magyarország Kormánya / njt.hu (közkincs)
- **Uniós metaadatok:** EUR-Lex (EU-s közkincs)

---

## Az eredeti projekt

Ez a projekt az [Ansvar Systems](https://ansvar.eu) (Stockholm, Svédország) Hungarian Law MCP-szerverének forkja.
