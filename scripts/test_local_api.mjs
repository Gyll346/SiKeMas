import assert from "node:assert/strict";
import { webcrypto } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

// Simulates IndexedDB auto-commit: any transaction left without pending IDB requests
// across a microtask boundary becomes inactive, catching async WebCrypto inside a tx.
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
      try {
        req.result = fn();
        if (typeof req.onsuccess === "function") req.onsuccess({ target: req });
      } catch (err) {
        req.error = err;
        if (typeof req.onerror === "function") req.onerror({ target: req });
      } finally {
        tx._pending -= 1;
        setTimeout(() => {
          if (tx._pending === 0 && tx._active) {
            tx._active = false;
            if (typeof tx.oncomplete === "function") tx.oncomplete();
          }
        }, 0);
      }
    });
    return req;
  }

  const db = {
    objectStoreNames: { contains: (n) => stores.has(n) },
    transaction(names) {
      const allowed = new Set(names);
      const tx = { _active: true, _pending: 0, oncomplete: null, onerror: null, onabort: null };
      setTimeout(() => {
        if (tx._pending === 0 && tx._active) {
          tx._active = false;
          if (typeof tx.oncomplete === "function") tx.oncomplete();
        }
      }, 0);
      return {
        get oncomplete() { return tx.oncomplete; },
        set oncomplete(v) { tx.oncomplete = v; },
        get onerror() { return tx.onerror; },
        set onerror(v) { tx.onerror = v; },
        get onabort() { return tx.onabort; },
        set onabort(v) { tx.onabort = v; },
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
              const next = (autoIds.get(name) || 1);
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
await api.request("/api/transaksi", {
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

console.log("LOCAL_API_REGRESSION_PASSED");
