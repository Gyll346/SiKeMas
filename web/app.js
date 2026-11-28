(function () {
  "use strict";

  const MODE_META = {
    modal_awal: {
      label: "Modal Awal",
      helper: "Catat dana awal yang tersedia di kas sebelum transaksi berjalan.",
      keteranganLabel: "Keterangan Modal Awal",
      placeholder: "Contoh: Modal kas awal toko hari ini",
      submitText: "Simpan Modal Awal",
      btnClass: "btn-primary",
      missingDesc: "Keterangan modal awal wajib diisi.",
    },
    masuk: {
      label: "Tambah Saldo",
      helper: "Catat penambahan uang ke kas beserta sumber asal uang tersebut.",
      keteranganLabel: "Dari Mana Uang Berasal",
      placeholder: "Contoh: Tambahan modal pemilik atau hasil penjualan tunai",
      submitText: "Simpan Tambah Saldo",
      btnClass: "btn-in",
      missingDesc: "Sumber asal uang wajib diisi.",
    },
    keluar: {
      label: "Keluarkan Uang",
      helper: "Catat pengeluaran kas beserta alasan penggunaan uang tersebut.",
      keteranganLabel: "Alasan Menggunakan Uang",
      placeholder: "Contoh: Pembelian bahan baku atau bayar listrik",
      submitText: "Catat Pengeluaran",
      btnClass: "btn-danger",
      missingDesc: "Alasan menggunakan uang wajib diisi.",
    },
  };

  const state = {
    mode: "modal_awal",
    filter: "semua",
    query: "",
    items: [],
    ringkasan: null,
    editReturnFocus: null,
    deleteTarget: null,
    deleteReturnFocus: null,
  };

  const el = {
    pmaLink: document.getElementById("pma-link"),
    themeToggle: document.getElementById("theme-toggle"),
    saldoSaatIni: document.getElementById("saldo-saat-ini"),
    jumlahInfo: document.getElementById("jumlah-transaksi-info"),
    totalModalAwal: document.getElementById("total-modal-awal"),
    totalMasuk: document.getElementById("total-masuk"),
    totalKeluar: document.getElementById("total-keluar"),
    tabs: Array.from(document.querySelectorAll(".mode-tab")),
    modeHelper: document.getElementById("mode-helper"),
    txForm: document.getElementById("tx-form"),
    txNominal: document.getElementById("tx-nominal"),
    txNominalErr: document.getElementById("tx-nominal-err"),
    txTanggal: document.getElementById("tx-tanggal"),
    txTanggalErr: document.getElementById("tx-tanggal-err"),
    txKeteranganLabel: document.getElementById("tx-keterangan-label"),
    txKeterangan: document.getElementById("tx-keterangan"),
    txKeteranganErr: document.getElementById("tx-keterangan-err"),
    txSubmit: document.getElementById("tx-submit"),
    formFeedback: document.getElementById("form-feedback"),
    filterBtns: Array.from(document.querySelectorAll(".filter-btn")),
    searchInput: document.getElementById("search-input"),
    refreshBtn: document.getElementById("refresh-btn"),
    ledgerCountInfo: document.getElementById("ledger-count-info"),
    loadingBox: document.getElementById("ledger-loading"),
    errorBox: document.getElementById("ledger-error"),
    errorText: document.getElementById("ledger-error-text"),
    retryBtn: document.getElementById("retry-btn"),
    emptyBox: document.getElementById("ledger-empty"),
    emptyText: document.getElementById("ledger-empty-text"),
    emptyActionBtn: document.getElementById("empty-action-btn"),
    tableWrap: document.getElementById("ledger-table-wrap"),
    tbody: document.getElementById("ledger-tbody"),
    editDialog: document.getElementById("edit-dialog"),
    editForm: document.getElementById("edit-form"),
    editId: document.getElementById("edit-id"),
    editJenis: document.getElementById("edit-jenis"),
    editNominal: document.getElementById("edit-nominal"),
    editNominalErr: document.getElementById("edit-nominal-err"),
    editTanggal: document.getElementById("edit-tanggal"),
    editTanggalErr: document.getElementById("edit-tanggal-err"),
    editKeteranganLabel: document.getElementById("edit-keterangan-label"),
    editKeterangan: document.getElementById("edit-keterangan"),
    editKeteranganErr: document.getElementById("edit-keterangan-err"),
    editFeedback: document.getElementById("edit-feedback"),
    editCloseBtn: document.getElementById("edit-close-btn"),
    editCancelBtn: document.getElementById("edit-cancel-btn"),
    editSaveBtn: document.getElementById("edit-save-btn"),
    deleteDialog: document.getElementById("delete-dialog"),
    deleteSummary: document.getElementById("delete-summary"),
    deleteFeedback: document.getElementById("delete-feedback"),
    deleteCloseBtn: document.getElementById("delete-close-btn"),
    deleteCancelBtn: document.getElementById("delete-cancel-btn"),
    deleteConfirmBtn: document.getElementById("delete-confirm-btn"),
    announcer: document.getElementById("status-announcer"),
  };

  function todayISO() {
    const now = new Date();
    const y = now.getFullYear();
    const m = String(now.getMonth() + 1).padStart(2, "0");
    const d = String(now.getDate()).padStart(2, "0");
    return y + "-" + m + "-" + d;
  }

  function formatRupiah(value) {
    const abs = Math.abs(Number(value) || 0);
    return (value < 0 ? "-Rp " : "Rp ") + abs.toLocaleString("id-ID");
  }

  function formatTanggal(isoDate) {
    if (!isoDate) return "";
    const parts = isoDate.split("-");
    if (parts.length !== 3) return isoDate;
    return parts[2] + "/" + parts[1] + "/" + parts[0];
  }

  function announce(msg) {
    el.announcer.textContent = "";
    window.requestAnimationFrame(function () {
      el.announcer.textContent = msg;
    });
  }

  function syncThemeUI() {
    const isDark = document.documentElement.dataset.theme === "dark";
    el.themeToggle.setAttribute("aria-pressed", String(isDark));
    el.themeToggle.textContent = isDark ? "Mode Terang" : "Mode Gelap";
  }

  function setMode(jenis) {
    if (!MODE_META[jenis]) return;
    state.mode = jenis;
    const meta = MODE_META[jenis];

    el.tabs.forEach(function (tab) {
      const selected = tab.dataset.jenis === jenis;
      tab.setAttribute("aria-selected", String(selected));
      tab.tabIndex = selected ? 0 : -1;
    });

    el.modeHelper.textContent = meta.helper;
    el.txKeteranganLabel.textContent = meta.keteranganLabel;
    el.txKeterangan.placeholder = meta.placeholder;
    el.txSubmit.textContent = meta.submitText;
    el.txSubmit.className = "btn btn-full " + meta.btnClass;
    clearFieldErrors(el.txForm);
    hideFeedback(el.formFeedback);
  }

  function setEditKeteranganLabel(jenis) {
    const meta = MODE_META[jenis] || MODE_META.modal_awal;
    el.editKeteranganLabel.textContent = meta.keteranganLabel;
  }

  function showFeedback(node, msg, isError) {
    node.textContent = msg;
    node.className = "feedback " + (isError ? "is-error" : "is-success");
    node.hidden = false;
  }

  function hideFeedback(node) {
    node.hidden = true;
    node.textContent = "";
  }

  function setFieldError(input, errNode, msg) {
    if (msg) {
      input.setAttribute("aria-invalid", "true");
      errNode.textContent = msg;
      errNode.hidden = false;
    } else {
      input.removeAttribute("aria-invalid");
      errNode.textContent = "";
      errNode.hidden = true;
    }
  }

  function clearFieldErrors(form) {
    form.querySelectorAll("[aria-invalid='true']").forEach(function (node) {
      node.removeAttribute("aria-invalid");
    });
    form.querySelectorAll(".field-error").forEach(function (node) {
      node.hidden = true;
      node.textContent = "";
    });
  }

  function validateInputs(jenis, nominalEl, nominalErrEl, tanggalEl, tanggalErrEl, ketEl, ketErrEl) {
    const meta = MODE_META[jenis] || MODE_META.modal_awal;
    let firstInvalid = null;

    const nominalVal = Number(nominalEl.value);
    if (!nominalEl.value || !Number.isInteger(nominalVal) || nominalVal <= 0) {
      setFieldError(nominalEl, nominalErrEl, "Nominal harus bilangan bulat lebih dari 0.");
      firstInvalid = firstInvalid || nominalEl;
    } else {
      setFieldError(nominalEl, nominalErrEl, "");
    }

    if (!tanggalEl.value) {
      setFieldError(tanggalEl, tanggalErrEl, "Tanggal wajib diisi.");
      firstInvalid = firstInvalid || tanggalEl;
    } else {
      setFieldError(tanggalEl, tanggalErrEl, "");
    }

    const ketVal = ketEl.value.trim();
    if (!ketVal) {
      setFieldError(ketEl, ketErrEl, meta.missingDesc);
      firstInvalid = firstInvalid || ketEl;
    } else {
      setFieldError(ketEl, ketErrEl, "");
    }

    if (firstInvalid) {
      firstInvalid.focus();
      return null;
    }

    return {
      jenis: jenis,
      nominal: nominalVal,
      tanggal: tanggalEl.value,
      keterangan: ketVal,
    };
  }

  function renderSummary(r) {
    if (!r) return;
    el.saldoSaatIni.textContent = formatRupiah(r.saldo_saat_ini);
    el.totalModalAwal.textContent = formatRupiah(r.total_modal_awal);
    el.totalMasuk.textContent = "+ " + formatRupiah(r.total_masuk);
    el.totalKeluar.textContent = "- " + formatRupiah(r.total_keluar);
    el.jumlahInfo.textContent = r.jumlah_transaksi === 0
      ? "Belum ada transaksi tercatat"
      : r.jumlah_transaksi + " transaksi tercatat";
  }

  function setLedgerViewState(view) {
    el.loadingBox.hidden = view !== "loading";
    el.errorBox.hidden = view !== "error";
    el.emptyBox.hidden = view !== "empty";
    el.tableWrap.hidden = view !== "table";
  }

  function renderRows(items, totalAll) {
    el.tbody.replaceChildren();
    el.ledgerCountInfo.textContent = "Menampilkan " + items.length + " dari " + totalAll + " transaksi";

    if (items.length === 0) {
      const hasFilters = state.filter !== "semua" || state.query.trim() !== "";
      if (hasFilters && totalAll > 0) {
        el.emptyText.textContent = "Tidak ada transaksi yang cocok dengan filter atau kata kunci Anda.";
        el.emptyActionBtn.textContent = "Reset Filter";
        el.emptyActionBtn.dataset.action = "reset";
      } else {
        el.emptyText.textContent = "Belum ada catatan kas. Mulai dengan mengisi modal awal pada formulir Catat Transaksi Kas.";
        el.emptyActionBtn.textContent = "Isi Modal Awal";
        el.emptyActionBtn.dataset.action = "focus-modal";
      }
      setLedgerViewState("empty");
      return;
    }

    const fragment = document.createDocumentFragment();
    items.forEach(function (item) {
      const tr = document.createElement("tr");

      const tdDate = document.createElement("td");
      tdDate.dataset.label = "Tanggal";
      tdDate.className = "tabular";
      tdDate.textContent = formatTanggal(item.tanggal);

      const tdDetail = document.createElement("td");
      tdDetail.dataset.label = "Jenis & Keterangan";
      tdDetail.className = "cell-detail";
      const badge = document.createElement("span");
      badge.className = "kind-badge is-" + item.jenis;
      badge.textContent = MODE_META[item.jenis] ? MODE_META[item.jenis].label : item.jenis;
      const desc = document.createElement("p");
      desc.className = "tx-desc";
      desc.textContent = item.keterangan;
      tdDetail.append(badge, desc);

      const tdNominal = document.createElement("td");
      tdNominal.dataset.label = "Nominal";
      tdNominal.className = "col-num tabular";
      const amtSpan = document.createElement("span");
      amtSpan.className = "amount-text " + (item.jenis === "keluar" ? "value-out" : "value-in");
      amtSpan.textContent = (item.jenis === "keluar" ? "- " : "+ ") + formatRupiah(item.nominal);
      tdNominal.appendChild(amtSpan);

      const tdSaldo = document.createElement("td");
      tdSaldo.dataset.label = "Saldo Setelah";
      tdSaldo.className = "col-num tabular";
      tdSaldo.textContent = formatRupiah(item.saldo_setelah);

      const tdActions = document.createElement("td");
      tdActions.dataset.label = "Aksi";
      tdActions.className = "col-actions cell-actions";
      const actionBox = document.createElement("div");
      actionBox.className = "row-actions";

      const editBtn = document.createElement("button");
      editBtn.type = "button";
      editBtn.className = "btn btn-outline btn-compact";
      editBtn.textContent = "Edit";
      editBtn.setAttribute("aria-label", "Edit transaksi " + item.keterangan);
      editBtn.addEventListener("click", function () {
        openEditDialog(item, editBtn);
      });

      const delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "btn btn-outline btn-compact";
      delBtn.textContent = "Hapus";
      delBtn.setAttribute("aria-label", "Hapus transaksi " + item.keterangan);
      delBtn.addEventListener("click", function () {
        openDeleteDialog(item, delBtn);
      });

      actionBox.append(editBtn, delBtn);
      tdActions.appendChild(actionBox);

      tr.append(tdDate, tdDetail, tdNominal, tdSaldo, tdActions);
      fragment.appendChild(tr);
    });

    el.tbody.appendChild(fragment);
    setLedgerViewState("table");
  }

  async function apiRequest(url, options) {
    const res = await fetch(url, options);
    const data = await res.json().catch(function () {
      return {};
    });
    if (!res.ok) {
      throw new Error(data.error || "Permintaan gagal diproses (" + res.status + ").");
    }
    return data;
  }

  async function loadLedger() {
    setLedgerViewState("loading");
    el.refreshBtn.disabled = true;

    try {
      const params = new URLSearchParams();
      if (state.filter && state.filter !== "semua") {
        params.set("jenis", state.filter);
      }
      if (state.query.trim() !== "") {
        params.set("q", state.query.trim());
      }
      const qs = params.toString();
      const data = await apiRequest("/api/transaksi" + (qs ? "?" + qs : ""));
      state.items = data.items || [];
      state.ringkasan = data.ringkasan;
      renderSummary(data.ringkasan);
      renderRows(state.items, data.ringkasan ? data.ringkasan.jumlah_transaksi : state.items.length);
    } catch (err) {
      el.errorText.textContent = "Gagal memuat catatan kas: " + err.message;
      setLedgerViewState("error");
    } finally {
      el.refreshBtn.disabled = false;
    }
  }

  function openEditDialog(item, triggerEl) {
    state.editReturnFocus = triggerEl;
    clearFieldErrors(el.editForm);
    hideFeedback(el.editFeedback);
    el.editId.value = String(item.id);
    el.editJenis.value = item.jenis;
    el.editNominal.value = String(item.nominal);
    el.editTanggal.value = item.tanggal;
    el.editKeterangan.value = item.keterangan;
    setEditKeteranganLabel(item.jenis);
    el.editDialog.showModal();
    el.editNominal.focus();
  }

  function closeEditDialog() {
    if (el.editDialog.open) {
      el.editDialog.close();
    }
  }

  function openDeleteDialog(item, triggerEl) {
    state.deleteTarget = item;
    state.deleteReturnFocus = triggerEl;
    hideFeedback(el.deleteFeedback);
    const label = MODE_META[item.jenis] ? MODE_META[item.jenis].label : item.jenis;
    el.deleteSummary.textContent =
      label + " sebesar " + formatRupiah(item.nominal) + " pada " + formatTanggal(item.tanggal) + " (" + item.keterangan + ").";
    el.deleteDialog.showModal();
    el.deleteCancelBtn.focus();
  }

  function closeDeleteDialog() {
    if (el.deleteDialog.open) {
      el.deleteDialog.close();
    }
  }

  function initEvents() {
    if (window.location.hostname) {
      el.pmaLink.href = window.location.protocol + "//" + window.location.hostname + ":8081";
    }

    el.themeToggle.addEventListener("click", function () {
      const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
      document.documentElement.dataset.theme = next;
      localStorage.setItem("sikemas_theme", next);
      syncThemeUI();
      announce("Tema diubah ke " + (next === "dark" ? "mode gelap" : "mode terang") + ".");
    });

    el.tabs.forEach(function (tab, idx) {
      tab.addEventListener("click", function () {
        setMode(tab.dataset.jenis);
      });
      tab.addEventListener("keydown", function (e) {
        let nextIdx = -1;
        if (e.key === "ArrowRight") nextIdx = (idx + 1) % el.tabs.length;
        else if (e.key === "ArrowLeft") nextIdx = (idx - 1 + el.tabs.length) % el.tabs.length;
        else if (e.key === "Home") nextIdx = 0;
        else if (e.key === "End") nextIdx = el.tabs.length - 1;
        if (nextIdx >= 0) {
          e.preventDefault();
          const target = el.tabs[nextIdx];
          setMode(target.dataset.jenis);
          target.focus();
        }
      });
    });

    el.txForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.formFeedback);
      const payload = validateInputs(
        state.mode,
        el.txNominal,
        el.txNominalErr,
        el.txTanggal,
        el.txTanggalErr,
        el.txKeterangan,
        el.txKeteranganErr
      );
      if (!payload) return;

      el.txSubmit.disabled = true;
      try {
        const res = await apiRequest("/api/transaksi", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        el.txNominal.value = "";
        el.txKeterangan.value = "";
        el.txTanggal.value = todayISO();
        showFeedback(el.formFeedback, res.message || "Transaksi berhasil dicatat.", false);
        announce(res.message || "Transaksi berhasil dicatat.");
        await loadLedger();
      } catch (err) {
        showFeedback(el.formFeedback, err.message, true);
      } finally {
        el.txSubmit.disabled = false;
      }
    });

    el.filterBtns.forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.filter = btn.dataset.filter;
        el.filterBtns.forEach(function (b) {
          const active = b === btn;
          b.classList.toggle("is-active", active);
          b.setAttribute("aria-pressed", String(active));
        });
        loadLedger();
      });
    });

    let searchTimer = null;
    el.searchInput.addEventListener("input", function () {
      state.query = el.searchInput.value;
      window.clearTimeout(searchTimer);
      searchTimer = window.setTimeout(loadLedger, 180);
    });

    el.refreshBtn.addEventListener("click", loadLedger);
    el.retryBtn.addEventListener("click", loadLedger);

    el.emptyActionBtn.addEventListener("click", function () {
      if (el.emptyActionBtn.dataset.action === "reset") {
        state.filter = "semua";
        state.query = "";
        el.searchInput.value = "";
        el.filterBtns.forEach(function (b) {
          const active = b.dataset.filter === "semua";
          b.classList.toggle("is-active", active);
          b.setAttribute("aria-pressed", String(active));
        });
        loadLedger();
      } else {
        setMode("modal_awal");
        el.txNominal.focus();
      }
    });

    el.editJenis.addEventListener("change", function () {
      setEditKeteranganLabel(el.editJenis.value);
    });
    el.editCloseBtn.addEventListener("click", closeEditDialog);
    el.editCancelBtn.addEventListener("click", closeEditDialog);
    el.editDialog.addEventListener("close", function () {
      if (state.editReturnFocus && document.contains(state.editReturnFocus)) {
        state.editReturnFocus.focus();
      }
      state.editReturnFocus = null;
    });

    el.editForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.editFeedback);
      const payload = validateInputs(
        el.editJenis.value,
        el.editNominal,
        el.editNominalErr,
        el.editTanggal,
        el.editTanggalErr,
        el.editKeterangan,
        el.editKeteranganErr
      );
      if (!payload) return;

      el.editSaveBtn.disabled = true;
      try {
        const res = await apiRequest("/api/transaksi/" + encodeURIComponent(el.editId.value), {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        closeEditDialog();
        showFeedback(el.formFeedback, res.message || "Transaksi berhasil diperbarui.", false);
        announce(res.message || "Transaksi berhasil diperbarui.");
        await loadLedger();
      } catch (err) {
        showFeedback(el.editFeedback, err.message, true);
      } finally {
        el.editSaveBtn.disabled = false;
      }
    });

    el.deleteCloseBtn.addEventListener("click", closeDeleteDialog);
    el.deleteCancelBtn.addEventListener("click", closeDeleteDialog);
    el.deleteDialog.addEventListener("close", function () {
      if (state.deleteReturnFocus && document.contains(state.deleteReturnFocus)) {
        state.deleteReturnFocus.focus();
      }
      state.deleteReturnFocus = null;
      state.deleteTarget = null;
    });

    el.deleteConfirmBtn.addEventListener("click", async function () {
      if (!state.deleteTarget) return;
      hideFeedback(el.deleteFeedback);
      el.deleteConfirmBtn.disabled = true;

      try {
        const res = await apiRequest("/api/transaksi/" + encodeURIComponent(state.deleteTarget.id), {
          method: "DELETE",
        });
        closeDeleteDialog();
        showFeedback(el.formFeedback, res.message || "Transaksi berhasil dihapus.", false);
        announce(res.message || "Transaksi berhasil dihapus.");
        await loadLedger();
      } catch (err) {
        showFeedback(el.deleteFeedback, err.message, true);
      } finally {
        el.deleteConfirmBtn.disabled = false;
      }
    });
  }

  syncThemeUI();
  el.txTanggal.value = todayISO();
  setMode("modal_awal");
  initEvents();
  loadLedger();
})();
