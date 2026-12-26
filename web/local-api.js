(function () {
  "use strict";

  const DB_NAME = "sikemas_offline_db";
  const DB_VERSION = 1;
  const META_LOGGED_OUT = "logged_out";

  let dbPromise = null;

  function isNativeOffline() {
    return Boolean(window.Capacitor && typeof window.Capacitor.isNativePlatform === "function" && window.Capacitor.isNativePlatform());
  }

  function openOfflineDB() {
    if (dbPromise) return dbPromise;
    dbPromise = new Promise(function (resolve, reject) {
      if (navigator.storage && navigator.storage.persist) {
        navigator.storage.persist().catch(function () {});
      }
      const req = indexedDB.open(DB_NAME, DB_VERSION);
      req.onupgradeneeded = function (e) {
        const db = e.target.result;
        if (!db.objectStoreNames.contains("akun_kas")) {
          db.createObjectStore("akun_kas", { keyPath: "id", autoIncrement: true });
        }
        if (!db.objectStoreNames.contains("transaksi")) {
          db.createObjectStore("transaksi", { keyPath: "id", autoIncrement: true });
        }
        if (!db.objectStoreNames.contains("pengguna")) {
          db.createObjectStore("pengguna", { keyPath: "id" });
        }
        if (!db.objectStoreNames.contains("meta")) {
          db.createObjectStore("meta", { keyPath: "key" });
        }
      };
      req.onsuccess = function () {
        seedInitialData(req.result).then(
          function () { resolve(req.result); },
          function (err) { dbPromise = null; reject(err); }
        );
      };
      req.onerror = function () {
        dbPromise = null;
        reject(req.error || new Error("Gagal membuka penyimpanan lokal."));
      };
    });
    return dbPromise;
  }

  // Runs all reads and writes in synchronous IDB callbacks inside a single transaction
  // so async/Promise awaits never trigger TransactionInactiveError on Android WebView.
  function execInTx(db, storeNames, mode, run) {
    return new Promise(function (resolve, reject) {
      let tx;
      try {
        tx = db.transaction(storeNames, mode);
      } catch (err) {
        reject(err);
        return;
      }
      let settled = false;
      let out;
      function abortWith(err) {
        if (settled) return;
        settled = true;
        try { tx.abort(); } catch (_) {}
        reject(err);
      }
      tx.onerror = function () {
        abortWith(tx.error || new Error("Transaksi penyimpanan gagal."));
      };
      tx.onabort = function () {
        abortWith(tx.error || new Error("Transaksi penyimpanan dibatalkan."));
      };
      tx.oncomplete = function () {
        if (!settled) {
          settled = true;
          resolve(out);
        }
      };
      function readAll(reqs, cb) {
        const results = new Array(reqs.length);
        let remaining = reqs.length;
        if (remaining === 0) {
          cb(results);
          return;
        }
        reqs.forEach(function (r, idx) {
          r.onsuccess = function () {
            results[idx] = r.result;
            remaining -= 1;
            if (remaining === 0) {
              try {
                cb(results);
              } catch (err) {
                abortWith(err);
              }
            }
          };
          r.onerror = function () {
            abortWith(r.error || new Error("Operasi penyimpanan gagal."));
          };
        });
      }
      try {
        run(tx, readAll, function done(val) { out = val; });
      } catch (err) {
        abortWith(err);
      }
    });
  }

  async function hashLocalPassword(password, saltHex) {
    const saltBytes = saltHex
      ? Uint8Array.from(saltHex.match(/.{2}/g).map(function (b) { return parseInt(b, 16); }))
      : crypto.getRandomValues(new Uint8Array(16));
    const sHex = Array.from(saltBytes).map(function (b) { return b.toString(16).padStart(2, "0"); }).join("");

    if (window.crypto && window.crypto.subtle) {
      const enc = new TextEncoder();
      const keyMat = await crypto.subtle.importKey("raw", enc.encode(password), "PBKDF2", false, ["deriveBits"]);
      const bits = await crypto.subtle.deriveBits(
        { name: "PBKDF2", salt: saltBytes, iterations: 100000, hash: "SHA-256" },
        keyMat,
        256
      );
      const hHex = Array.from(new Uint8Array(bits)).map(function (b) { return b.toString(16).padStart(2, "0"); }).join("");
      return sHex + "$" + hHex;
    }
    return "plain$" + password;
  }

  async function verifyLocalPassword(password, stored) {
    if (!stored) return false;
    const idx = stored.indexOf("$");
    if (idx < 0) return false;
    const prefix = stored.slice(0, idx);
    if (prefix === "plain") return password === stored.slice(idx + 1);
    const computed = await hashLocalPassword(password, prefix);
    return computed === stored;
  }

  async function seedInitialData(db) {
    await execInTx(db, ["akun_kas"], "readwrite", function (tx, readAll) {
      const akunStore = tx.objectStore("akun_kas");
      readAll([akunStore.count()], function (counts) {
        if (counts[0] === 0) {
          akunStore.put({ id: 1, nama: "Kas Tunai" });
          akunStore.put({ id: 2, nama: "Rekening Bank" });
        }
      });
    });

    const userCount = await execInTx(db, ["pengguna"], "readonly", function (tx, readAll, done) {
      readAll([tx.objectStore("pengguna").count()], function (counts) {
        done(counts[0]);
      });
    });

    if (userCount === 0) {
      const hash = await hashLocalPassword("sikemas123", "");
      await execInTx(db, ["pengguna"], "readwrite", function (tx) {
        tx.objectStore("pengguna").put({ id: 1, username: "admin", passwordHash: hash });
      });
    }
  }

  function delta(jenis, nominal) {
    return jenis === "keluar" ? -nominal : nominal;
  }

  function buildLedgerView(accounts, rawTx, params) {
    const akunMap = new Map();
    const akunSummary = accounts
      .slice()
      .sort(function (a, b) { return a.id - b.id; })
      .map(function (ak) {
        const entry = { id: ak.id, nama: ak.nama, saldo: 0 };
        akunMap.set(ak.id, entry);
        return entry;
      });

    const sortedAsc = rawTx.slice().sort(function (a, b) {
      if (a.tanggal !== b.tanggal) return a.tanggal < b.tanggal ? -1 : 1;
      return a.id - b.id;
    });

    let totalSaldo = 0;
    let totalModal = 0;
    let totalMasuk = 0;
    let totalKeluar = 0;
    const runningByAkun = new Map();

    const enrichedAsc = sortedAsc.map(function (t) {
      const d = delta(t.jenis, t.nominal);
      totalSaldo += d;
      if (t.jenis === "modal_awal") totalModal += t.nominal;
      else if (t.jenis === "masuk") totalMasuk += t.nominal;
      else totalKeluar += t.nominal;

      const akunEntry = akunMap.get(t.akun_id);
      if (akunEntry) akunEntry.saldo += d;

      const nextAkunSaldo = (runningByAkun.get(t.akun_id) || 0) + d;
      runningByAkun.set(t.akun_id, nextAkunSaldo);

      return {
        id: t.id,
        akun_id: t.akun_id,
        akun_nama: akunEntry ? akunEntry.nama : "Akun #" + t.akun_id,
        jenis: t.jenis,
        nominal: t.nominal,
        keterangan: t.keterangan,
        tanggal: t.tanggal,
        saldo_setelah: nextAkunSaldo,
      };
    });

    const filterAkun = params.get("akun_id");
    const filterJenis = params.get("jenis");
    const dari = params.get("dari") || "";
    const sampai = params.get("sampai") || "";
    const q = (params.get("q") || "").trim().toLowerCase();

    const matchedDesc = [];
    const recap = { total_modal_awal: 0, total_masuk: 0, total_keluar: 0, selisih_bersih: 0, total_cocok: 0 };

    for (let i = enrichedAsc.length - 1; i >= 0; i--) {
      const item = enrichedAsc[i];
      if (filterAkun && filterAkun !== "semua" && String(item.akun_id) !== filterAkun) continue;
      if (filterJenis && filterJenis !== "semua" && item.jenis !== filterJenis) continue;
      if (dari && item.tanggal < dari) continue;
      if (sampai && item.tanggal > sampai) continue;
      if (q && item.keterangan.toLowerCase().indexOf(q) === -1) continue;

      recap.total_cocok += 1;
      if (item.jenis === "modal_awal") recap.total_modal_awal += item.nominal;
      else if (item.jenis === "masuk") recap.total_masuk += item.nominal;
      else recap.total_keluar += item.nominal;
      matchedDesc.push(item);
    }
    recap.selisih_bersih = recap.total_modal_awal + recap.total_masuk - recap.total_keluar;

    const limit = Math.min(200, Math.max(1, parseInt(params.get("limit") || "25", 10) || 25));
    const offset = Math.max(0, parseInt(params.get("offset") || "0", 10) || 0);
    const pageItems = matchedDesc.slice(offset, offset + limit);

    return {
      ringkasan: {
        saldo_saat_ini: totalSaldo,
        total_modal_awal: totalModal,
        total_masuk: totalMasuk,
        total_keluar: totalKeluar,
        jumlah_transaksi: rawTx.length,
        akun: akunSummary,
      },
      rekap_periode: recap,
      items: pageItems,
      has_more: offset + pageItems.length < matchedDesc.length,
      matchedAsc: matchedDesc.slice().reverse(),
    };
  }

  function makeErr(status, message) {
    const err = new Error(message);
    err.status = status;
    return err;
  }

  function validateTxInput(body) {
    const akunId = Number(body.akun_id) || 1;
    const jenis = body.jenis;
    const nominal = Number(body.nominal);
    const ket = String(body.keterangan || "").trim();
    const tanggal = String(body.tanggal || "").trim();

    if (akunId <= 0) throw makeErr(400, "Akun kas tidak valid.");
    if (jenis !== "modal_awal" && jenis !== "masuk" && jenis !== "keluar") {
      throw makeErr(400, "Jenis transaksi harus modal_awal, masuk, atau keluar.");
    }
    if (!Number.isInteger(nominal) || nominal <= 0) {
      throw makeErr(400, "Nominal uang harus lebih besar dari 0.");
    }
    if (!ket) throw makeErr(400, "Keterangan transaksi wajib diisi.");
    if (ket.length > 255) throw makeErr(400, "Keterangan maksimal 255 karakter.");
    if (!/^\d{4}-\d{2}-\d{2}$/.test(tanggal)) {
      throw makeErr(400, "Format tanggal harus YYYY-MM-DD.");
    }
    return { akun_id: akunId, jenis: jenis, nominal: nominal, keterangan: ket, tanggal: tanggal };
  }

  function accountSaldo(rows, akunId) {
    let sum = 0;
    rows.forEach(function (r) {
      if (r.akun_id === akunId) sum += delta(r.jenis, r.nominal);
    });
    return sum;
  }

  function requireLocalUser(db) {
    return execInTx(db, ["pengguna", "meta"], "readonly", function (tx, readAll, done) {
      readAll([
        tx.objectStore("meta").get(META_LOGGED_OUT),
        tx.objectStore("pengguna").get(1),
      ], function (res) {
        const loggedOut = res[0];
        const user = res[1];
        if (loggedOut && loggedOut.value === true) {
          throw makeErr(401, "Silakan masuk terlebih dahulu.");
        }
        if (!user) throw makeErr(401, "Akun tidak ditemukan.");
        done(user);
      });
    });
  }

  function csvCell(val) {
    const s = String(val == null ? "" : val);
    const safe = /^[=+\-@\t\r]/.test(s) ? "'" + s : s;
    return '"' + safe.replace(/"/g, '""') + '"';
  }

  async function localRequest(url, options) {
    const db = await openOfflineDB();
    const parsedUrl = new URL(url, window.location.origin);
    const path = parsedUrl.pathname;
    const method = (options && options.method ? options.method : "GET").toUpperCase();
    const body = options && options.body ? JSON.parse(options.body) : {};

    if (path === "/api/me" && method === "GET") {
      const u = await requireLocalUser(db);
      return { id: u.id, username: u.username };
    }

    if (path === "/api/login" && method === "POST") {
      const uname = String(body.username || "").trim();
      const pass = String(body.password || "");
      const user = await execInTx(db, ["pengguna"], "readonly", function (tx, readAll, done) {
        readAll([tx.objectStore("pengguna").get(1)], function (res) {
          done(res[0]);
        });
      });
      // Verify PBKDF2 password outside IndexedDB transactions so async crypto never triggers TransactionInactiveError.
      if (!user || uname !== user.username || !(await verifyLocalPassword(pass, user.passwordHash))) {
        throw makeErr(401, "Username atau password salah.");
      }
      await execInTx(db, ["meta"], "readwrite", function (tx) {
        tx.objectStore("meta").put({ key: META_LOGGED_OUT, value: false });
      });
      return { id: user.id, username: user.username };
    }

    if (path === "/api/logout" && method === "POST") {
      await execInTx(db, ["meta"], "readwrite", function (tx) {
        tx.objectStore("meta").put({ key: META_LOGGED_OUT, value: true });
      });
      return { message: "Berhasil keluar." };
    }

    const activeUser = await requireLocalUser(db);

    if (path === "/api/me" && method === "PUT") {
      const nextName = String(body.username || "").trim() || activeUser.username;
      const oldPass = String(body.password_lama || "");
      const newPass = String(body.password_baru || "");
      if (nextName.length < 3 || nextName.length > 60) {
        throw makeErr(400, "Nama pengguna harus 3 sampai 60 karakter.");
      }
      if (!oldPass) throw makeErr(400, "Password saat ini wajib diisi.");
      if (!(await verifyLocalPassword(oldPass, activeUser.passwordHash))) {
        throw makeErr(401, "Password saat ini salah.");
      }
      if (newPass && (newPass.length < 6 || newPass.length > 128)) {
        throw makeErr(400, "Password baru minimal 6 karakter.");
      }
      const nextHash = newPass ? await hashLocalPassword(newPass, "") : activeUser.passwordHash;
      await execInTx(db, ["pengguna"], "readwrite", function (tx) {
        tx.objectStore("pengguna").put({ id: activeUser.id, username: nextName, passwordHash: nextHash });
      });
      return { id: activeUser.id, username: nextName, message: "Akun pengguna berhasil diperbarui." };
    }

    if (path === "/api/transaksi" && method === "GET") {
      return execInTx(db, ["akun_kas", "transaksi"], "readonly", function (tx, readAll, done) {
        readAll([
          tx.objectStore("akun_kas").getAll(),
          tx.objectStore("transaksi").getAll(),
        ], function (res) {
          const view = buildLedgerView(res[0], res[1], parsedUrl.searchParams);
          done({
            ringkasan: view.ringkasan,
            rekap_periode: view.rekap_periode,
            items: view.items,
            has_more: view.has_more,
          });
        });
      });
    }

    if (path === "/api/transaksi/export" && method === "GET") {
      return execInTx(db, ["akun_kas", "transaksi"], "readonly", function (tx, readAll, done) {
        readAll([
          tx.objectStore("akun_kas").getAll(),
          tx.objectStore("transaksi").getAll(),
        ], function (res) {
          const view = buildLedgerView(res[0], res[1], parsedUrl.searchParams);
          const lines = ["ID,Tanggal,Akun,Jenis,Nominal,Saldo Setelah Akun,Keterangan"];
          view.matchedAsc.forEach(function (t) {
            lines.push([t.id, t.tanggal, t.akun_nama, t.jenis, t.nominal, t.saldo_setelah, t.keterangan].map(csvCell).join(","));
          });
          done({ csv: "\uFEFF" + lines.join("\r\n") });
        });
      });
    }

    if (path === "/api/transaksi" && method === "POST") {
      const input = validateTxInput(body);
      return execInTx(db, ["akun_kas", "transaksi"], "readwrite", function (tx, readAll, done) {
        const akunStore = tx.objectStore("akun_kas");
        const txStore = tx.objectStore("transaksi");
        readAll([akunStore.get(input.akun_id), txStore.getAll()], function (res) {
          const akun = res[0];
          const rows = res[1];
          if (!akun) throw makeErr(400, "Akun kas tidak ditemukan.");
          const saldo = accountSaldo(rows, input.akun_id);
          if (saldo + delta(input.jenis, input.nominal) < 0) {
            throw makeErr(422, "Saldo akun " + akun.nama + " tidak mencukupi. Tersedia Rp " + saldo + ", pengeluaran diminta Rp " + input.nominal + ".");
          }
          readAll([txStore.add(input)], function (added) {
            done({ id: added[0], message: "Transaksi berhasil dicatat." });
          });
        });
      });
    }

    if (path === "/api/transfer" && method === "POST") {
      const dariId = Number(body.dari_akun_id);
      const keId = Number(body.ke_akun_id);
      const nominal = Number(body.nominal);
      const tanggal = String(body.tanggal || "").trim();
      const ket = String(body.keterangan || "").trim();
      if (!dariId || !keId) throw makeErr(400, "Akun asal dan akun tujuan wajib dipilih.");
      if (dariId === keId) throw makeErr(400, "Akun asal dan akun tujuan tidak boleh sama.");
      if (!Number.isInteger(nominal) || nominal <= 0) throw makeErr(400, "Nominal transfer harus lebih besar dari 0.");
      if (!/^\d{4}-\d{2}-\d{2}$/.test(tanggal)) throw makeErr(400, "Format tanggal harus YYYY-MM-DD.");

      return execInTx(db, ["akun_kas", "transaksi"], "readwrite", function (tx, readAll, done) {
        const akunStore = tx.objectStore("akun_kas");
        const txStore = tx.objectStore("transaksi");
        readAll([
          akunStore.get(dariId),
          akunStore.get(keId),
          txStore.getAll(),
        ], function (res) {
          const dariAkun = res[0];
          const keAkun = res[1];
          const rows = res[2];
          if (!dariAkun || !keAkun) throw makeErr(400, "Akun asal atau tujuan tidak ditemukan.");
          const saldoDari = accountSaldo(rows, dariId);
          if (saldoDari - nominal < 0) {
            throw makeErr(422, "Saldo akun " + dariAkun.nama + " tidak mencukupi untuk transfer.");
          }
          const suffix = ket ? ": " + ket : "";
          txStore.add({ akun_id: dariId, jenis: "keluar", nominal: nominal, keterangan: "Transfer ke " + keAkun.nama + suffix, tanggal: tanggal });
          txStore.add({ akun_id: keId, jenis: "masuk", nominal: nominal, keterangan: "Transfer dari " + dariAkun.nama + suffix, tanggal: tanggal });
          done({ message: "Transfer dari " + dariAkun.nama + " ke " + keAkun.nama + " berhasil dicatat." });
        });
      });
    }

    if (path === "/api/transaksi/bulk-delete" && method === "POST") {
      const rawIds = Array.isArray(body.ids) ? body.ids : [];
      const idSet = new Set();
      rawIds.forEach(function (v) {
        const n = Number(v);
        if (Number.isInteger(n) && n > 0) idSet.add(n);
      });
      if (idSet.size === 0) throw makeErr(400, "Pilih minimal 1 transaksi untuk dihapus.");
      if (idSet.size > 500) throw makeErr(400, "Maksimal 500 transaksi dapat dihapus sekaligus.");
      return execInTx(db, ["akun_kas", "transaksi"], "readwrite", function (tx, readAll, done) {
        const akunStore = tx.objectStore("akun_kas");
        const txStore = tx.objectStore("transaksi");
        readAll([akunStore.getAll(), txStore.getAll()], function (res) {
          const accounts = res[0];
          const rows = res[1];
          const targets = rows.filter(function (r) { return idSet.has(r.id); });
          if (targets.length === 0) throw makeErr(404, "Transaksi terpilih tidak ditemukan.");

          const akunById = new Map(accounts.map(function (a) { return [a.id, a.nama]; }));
          const removedDeltas = new Map();
          targets.forEach(function (t) {
            removedDeltas.set(t.akun_id, (removedDeltas.get(t.akun_id) || 0) + delta(t.jenis, t.nominal));
          });
          removedDeltas.forEach(function (removedDelta, akunId) {
            const nextSaldo = accountSaldo(rows, akunId) - removedDelta;
            if (nextSaldo < 0) {
              throw makeErr(422, "Transaksi terpilih tidak dapat dihapus karena saldo akun " + (akunById.get(akunId) || ("Akun #" + akunId)) + " akan menjadi negatif.");
            }
          });
          targets.forEach(function (t) {
            txStore.delete(t.id);
          });
          done({ deleted: targets.length, message: targets.length + " transaksi berhasil dihapus." });
        });
      });
    }

    if (path.indexOf("/api/transaksi/") === 0) {
      const id = Number(path.slice("/api/transaksi/".length));
      if (!Number.isInteger(id) || id <= 0) throw makeErr(400, "ID transaksi tidak valid.");
      if (method !== "PUT" && method !== "DELETE") {
        throw makeErr(405, "Metode tidak diizinkan.");
      }
      const input = method === "PUT" ? validateTxInput(body) : null;
      return execInTx(db, ["akun_kas", "transaksi"], "readwrite", function (tx, readAll, done) {
        const akunStore = tx.objectStore("akun_kas");
        const txStore = tx.objectStore("transaksi");
        readAll([
          akunStore.getAll(),
          txStore.getAll(),
          txStore.get(id),
        ], function (res) {
          const accounts = res[0];
          const rows = res[1];
          const target = res[2];
          if (!target) throw makeErr(404, "Transaksi tidak ditemukan.");

          const akunById = new Map(accounts.map(function (a) { return [a.id, a.nama]; }));

          if (method === "PUT") {
            if (!akunById.has(input.akun_id)) throw makeErr(400, "Akun kas tidak ditemukan.");
            const balances = new Map();
            balances.set(target.akun_id, accountSaldo(rows, target.akun_id) - delta(target.jenis, target.nominal));
            const curInBal = balances.has(input.akun_id) ? balances.get(input.akun_id) : accountSaldo(rows, input.akun_id);
            balances.set(input.akun_id, curInBal + delta(input.jenis, input.nominal));
            balances.forEach(function (nextBal, akunId) {
              if (nextBal < 0) throw makeErr(422, "Perubahan ditolak karena saldo akun " + akunById.get(akunId) + " akan menjadi negatif.");
            });
            txStore.put({ id: id, akun_id: input.akun_id, jenis: input.jenis, nominal: input.nominal, keterangan: input.keterangan, tanggal: input.tanggal });
            done({ id: id, message: "Transaksi berhasil diperbarui." });
            return;
          }

          const nextSaldo = accountSaldo(rows, target.akun_id) - delta(target.jenis, target.nominal);
          if (nextSaldo < 0) {
            throw makeErr(422, "Transaksi tidak dapat dihapus karena saldo akun " + akunById.get(target.akun_id) + " akan menjadi negatif.");
          }
          txStore.delete(id);
          done({ id: id, message: "Transaksi berhasil dihapus." });
        });
      });
    }

    if (path === "/api/akun" && method === "POST") {
      const nama = String(body.nama || "").trim();
      if (!nama || nama.length > 80) throw makeErr(400, "Nama akun kas wajib diisi (maksimal 80 karakter).");
      return execInTx(db, ["akun_kas"], "readwrite", function (tx, readAll, done) {
        const store = tx.objectStore("akun_kas");
        readAll([store.getAll()], function (res) {
          const existing = res[0];
          if (existing.some(function (a) { return a.nama.toLowerCase() === nama.toLowerCase(); })) {
            throw makeErr(409, "Nama akun kas sudah ada.");
          }
          readAll([store.add({ nama: nama })], function (added) {
            done({ id: added[0], nama: nama, message: "Akun kas berhasil ditambahkan." });
          });
        });
      });
    }

    if (path.indexOf("/api/akun/") === 0 && method === "DELETE") {
      const id = Number(path.slice("/api/akun/".length));
      if (!Number.isInteger(id) || id <= 0) throw makeErr(400, "ID akun kas tidak valid.");
      return execInTx(db, ["akun_kas", "transaksi"], "readwrite", function (tx, readAll, done) {
        const akunStore = tx.objectStore("akun_kas");
        const txStore = tx.objectStore("transaksi");
        readAll([akunStore.getAll(), txStore.getAll()], function (res) {
          const accounts = res[0];
          const rows = res[1];
          const target = accounts.find(function (a) { return a.id === id; });
          if (!target) throw makeErr(404, "Akun kas tidak ditemukan.");
          if (accounts.length <= 1) throw makeErr(422, "Minimal harus ada 1 akun kas aktif.");
          const used = rows.filter(function (r) { return r.akun_id === id; }).length;
          if (used > 0) {
            throw makeErr(409, 'Akun "' + target.nama + '" masih memiliki ' + used + " transaksi. Hapus atau pindahkan transaksinya terlebih dahulu.");
          }
          akunStore.delete(id);
          done({ id: id, message: 'Akun kas "' + target.nama + '" berhasil dihapus.' });
        });
      });
    }

    throw makeErr(404, "Endpoint lokal tidak dikenali.");
  }

  window.sikemasLocal = {
    isNativeOffline: isNativeOffline,
    request: localRequest,
  };
})();
