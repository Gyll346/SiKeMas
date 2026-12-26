import assert from "node:assert/strict";
import { webcrypto } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

// Simulates strict IndexedDB auto-commit: once a task's synchronous IDB callback
// finishes with zero pending requests, the transaction closes in a microtask.
function createFakeIndexedDB() {
  const stores = new Map([
    ["akun_kas", new Map()],
    ["transaksi", new Map()],
    ["pengguna", new Map()],
    ["meta", new Map()],
  ]);
  const autoIds = new Map([["akun_kas", 1], ["transaksi", 1]]);

  function runReq(tx, fn) {
    if (!tx._active) {
      throw new Error("TransactionInactiveError: transaction has already finished");
    }
    tx._pending += 1;
    const req = { onsuccess: null, onerror: null, result: undefined, error: null };
    queueMicrotask(() => {
      if (!tx._active) {
        tx._pending -= 1;
        return;
      }
      try {
        req.result = fn();
        if (typeof req.onsuccess === "function") req.onsuccess({ target: req });
      } catch (err) {
        req.error = err;
        if (typeof req.onerror === "function") req.onerror({ target: req });
      } finally {
        tx._pending -= 1;
        queueMicrotask(() => {
          if (tx._pending === 0 && tx._active) {
            tx._active = false;
            if (typeof tx.oncomplete === "function") tx.oncomplete();
          }
        });
      }
    });
    return req;
  }

  const db = {
    objectStoreNames: { contains: (n) => stores.has(n) },
    transaction(names) {
      const allowed = new Set(names);
      const snapshot = new Map(Array.from(stores.entries()).map(([k, v]) => [k, structuredClone(v)]));
      const tx = { _active: true, _pending: 0, oncomplete: null, onerror: null, onabort: null };
      queueMicrotask(() => {
        if (tx._pending === 0 && tx._active) {
          tx._active = false;
          if (typeof tx.oncomplete === "function") tx.oncomplete();
        }
      });
      return {
        get oncomplete() { return tx.oncomplete; },
        set oncomplete(v) { tx.oncomplete = v; },
        get onerror() { return tx.onerror; },
        set onerror(v) { tx.onerror = v; },
        get onabort() { return tx.onabort; },
        set onabort(v) { tx.onabort = v; },
        abort() {
          if (!tx._active) return;
          tx._active = false;
          for (const [k, v] of snapshot.entries()) {
            stores.set(k, v);
          }
          if (typeof tx.onabort === "function") tx.onabort();
        },
        objectStore(name) {
          assert.ok(allowed.has(name), `Store ${name} not in transaction scope`);
          const map = stores.get(name);
          return {
            count: () => runReq(tx, () => map.size),
            get: (k) => runReq(tx, () => map.get(k)),
            getAll: () => runReq(tx, () => Array.from(map.values())),
            put: (v) => runReq(tx, () => {
              const key = v.id ?? v.key;
              map.set(key, structuredClone(v));
              return key;
            }),
            add: (v) => runReq(tx, () => {
              let next = autoIds.get(name) || 1;
              while (map.has(next)) next += 1;
              autoIds.set(name, next + 1);
              const rec = { ...structuredClone(v), id: next };
              map.set(next, rec);
              return next;
            }),
            delete: (k) => runReq(tx, () => map.delete(k)),
          };
        },
      };
    },
  };

  return {
    open() {
      const req = { onupgradeneeded: null, onsuccess: null, onerror: null, result: db };
      queueMicrotask(() => {
        if (typeof req.onupgradeneeded === "function") req.onupgradeneeded({ target: req });
        if (typeof req.onsuccess === "function") req.onsuccess({ target: req });
      });
      return req;
    },
  };
}

const windowObj = {
  location: { origin: "https://localhost" },
  Capacitor: { isNativePlatform: () => true },
  crypto: webcrypto,
};
windowObj.window = windowObj;

const context = vm.createContext({
  window: windowObj,
  indexedDB: createFakeIndexedDB(),
  crypto: webcrypto,
  navigator: {},
  TextEncoder,
  URL,
  Uint8Array,
  Map,
  Promise,
  Error,
  Number,
  String,
  Boolean,
  Array,
  Math,
  JSON,
  parseInt,
});

const code = fs.readFileSync(path.resolve("web/local-api.js"), "utf8");
vm.runInContext(code, context);

const api = windowObj.sikemasLocal;
assert.equal(api.isNativeOffline(), true);

// 1. Default session active on fresh app
const me1 = await api.request("/api/me");
assert.equal(me1.username, "admin");

// 2. Update username + password
const updated = await api.request("/api/me", {
  method: "PUT",
  body: JSON.stringify({
    username: "ragyl.alf",
    password_lama: "sikemas123",
    password_baru: "Rahasia#2026",
  }),
});
assert.equal(updated.username, "ragyl.alf");

// 3. Logout clears session
await api.request("/api/logout", { method: "POST" });
await assert.rejects(() => api.request("/api/me"), { status: 401 });

// 4. Old credentials rejected
await assert.rejects(
  () => api.request("/api/login", {
    method: "POST",
    body: JSON.stringify({ username: "admin", password: "sikemas123" }),
  }),
  { status: 401 }
);

// 5. New credentials succeed without TransactionInactiveError
const logged = await api.request("/api/login", {
  method: "POST",
  body: JSON.stringify({ username: "ragyl.alf", password: "Rahasia#2026" }),
});
assert.equal(logged.username, "ragyl.alf");

const me2 = await api.request("/api/me");
assert.equal(me2.username, "ragyl.alf");

// 6. Cash ledger write & insufficient balance guard
const tx1 = await api.request("/api/transaksi", {
  method: "POST",
  body: JSON.stringify({
    akun_id: 1,
    jenis: "modal_awal",
    nominal: 100000,
    tanggal: "2026-11-30",
    keterangan: "Modal uji",
  }),
});
await assert.rejects(
  () => api.request("/api/transaksi", {
    method: "POST",
    body: JSON.stringify({
      akun_id: 1,
      jenis: "keluar",
      nominal: 200000,
      tanggal: "2026-11-30",
      keterangan: "Overdraft",
    }),
  }),
  { status: 422 }
);

// 7. Add, reject-busy, delete empty account, and last-account guard
const newAkun = await api.request("/api/akun", {
  method: "POST",
  body: JSON.stringify({ nama: "Dompet E-Wallet" }),
});
assert.ok(newAkun.id >= 3);

await assert.rejects(() => api.request("/api/akun/1", { method: "DELETE" }), { status: 409 });

const delNew = await api.request("/api/akun/" + newAkun.id, { method: "DELETE" });
assert.equal(delNew.id, newAkun.id);

const delBank = await api.request("/api/akun/2", { method: "DELETE" });
assert.equal(delBank.id, 2);

await assert.rejects(() => api.request("/api/akun/999", { method: "DELETE" }), { status: 404 });

// 8. Cannot delete the last remaining account even after removing its transaction
await api.request("/api/transaksi/" + tx1.id, { method: "DELETE" });
await assert.rejects(() => api.request("/api/akun/1", { method: "DELETE" }), { status: 422 });

// 9. Transfer between accounts + edit transaction + export CSV
const bank2 = await api.request("/api/akun", {
  method: "POST",
  body: JSON.stringify({ nama: "Bank Baru" }),
});
const tx2 = await api.request("/api/transaksi", {
  method: "POST",
  body: JSON.stringify({
    akun_id: 1,
    jenis: "modal_awal",
    nominal: 250000,
    tanggal: "2026-12-26",
    keterangan: "Modal kedua",
  }),
});
await api.request("/api/transfer", {
  method: "POST",
  body: JSON.stringify({
    dari_akun_id: 1,
    ke_akun_id: bank2.id,
    nominal: 50000,
    tanggal: "2026-12-26",
    keterangan: "Setor",
  }),
});
await api.request("/api/transaksi/" + tx2.id, {
  method: "PUT",
  body: JSON.stringify({
    akun_id: 1,
    jenis: "modal_awal",
    nominal: 300000,
    tanggal: "2026-12-26",
    keterangan: "Modal revisi",
  }),
});
const ledger = await api.request("/api/transaksi?limit=25&offset=0");
assert.equal(ledger.ringkasan.saldo_saat_ini, 300000);
assert.equal(ledger.ringkasan.akun.length, 2);
const csvRes = await api.request("/api/transaksi/export");
assert.ok(csvRes.csv.includes("Modal revisi"));

// 10. Atomic bulk delete: reject partial overdraft, accept deleting paired modal + keluar together
const bulkModal = await api.request("/api/transaksi", {
  method: "POST",
  body: JSON.stringify({
    akun_id: 1,
    jenis: "modal_awal",
    nominal: 100000,
    tanggal: "2026-12-26",
    keterangan: "Bulk modal",
  }),
});
const bulkOut = await api.request("/api/transaksi", {
  method: "POST",
  body: JSON.stringify({
    akun_id: 1,
    jenis: "keluar",
    nominal: 320000,
    tanggal: "2026-12-26",
    keterangan: "Bulk keluar",
  }),
});
await assert.rejects(
  () => api.request("/api/transaksi/bulk-delete", {
    method: "POST",
    body: JSON.stringify({ ids: [bulkModal.id] }),
  }),
  { status: 422 }
);
const bulkRes = await api.request("/api/transaksi/bulk-delete", {
  method: "POST",
  body: JSON.stringify({ ids: [bulkModal.id, bulkOut.id] }),
});
assert.equal(bulkRes.deleted, 2);
await assert.rejects(
  () => api.request("/api/transaksi/bulk-delete", {
    method: "POST",
    body: JSON.stringify({ ids: [] }),
  }),
  { status: 400 }
);

console.log("LOCAL_API_REGRESSION_PASSED");
