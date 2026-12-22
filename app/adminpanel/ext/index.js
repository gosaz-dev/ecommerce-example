// Gosaz Shop Enterprise Admin UI Extension:
// - Live Operations Command Center (Orders, Inventory/Transfers, Procurement POs, B2B RFQs, RMAs, Gift Cards)
// - Commerce Pulse Dashboard Widget
// - Custom USD Field Editors for product_variants.price_cents & company_accounts.credit_limit_cents
// - Custom Action Form for cancel_orders
// Uses api.react and api.ui from window.GosazAdmin (no bundled React).

export default function init(api) {
  const React = api.react;
  const h = React.createElement;
  const ui = api.ui || {};

  const Card = ui.Card || ((props) => h("div", { style: { border: "1px solid #334155", borderRadius: 12, padding: 16, marginBottom: 16 } }, props.children));
  const CardHeader = ui.CardHeader || ((props) => h("div", { style: { marginBottom: 12 } }, props.children));
  // Always render h2 inside Ops Command Center sections to preserve accessible h1 -> h2 hierarchy.
  const SectionHeading = (props) => h("h2", { style: { margin: 0, fontSize: 16, fontWeight: 700 } }, props.children);
  const CardContent = ui.CardContent || ((props) => h("div", null, props.children));
  const Button = ui.Button || ((props) => h("button", { ...props, style: { padding: "6px 12px", borderRadius: 6, cursor: "pointer", ...(props.style || {}) } }, props.children));
  const Badge = ui.Badge || ((props) => h("span", { style: { padding: "2px 8px", borderRadius: 999, fontSize: 12, border: "1px solid currentColor" } }, props.children));
  const Input = ui.Input || ((p) => h("input", p));

  function fmtMoney(cents) {
    return "$" + ((Number(cents) || 0) / 100).toFixed(2);
  }

  async function apiFetch(path, options = {}) {
    const token = localStorage.getItem("admin_token") || "";
    const res = await fetch(path, {
      ...options,
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: "Bearer " + token } : {}),
        ...(options.headers || {}),
      },
    });
    const text = await res.text();
    let json = null;
    try { json = text ? JSON.parse(text) : null; } catch (_) {}
    if (!res.ok) {
      const baseMsg = (json && (json.detail || json.error || json.message)) || ("HTTP " + res.status);
      const reqId = (json && json.request_id) || res.headers.get("X-Request-ID") || "";
      throw new Error(reqId ? `${baseMsg} (Request ID: ${reqId})` : baseMsg);
    }
    return json;
  }

  function OpsCommandCenter() {
    const [data, setData] = React.useState(null);
    const [loading, setLoading] = React.useState(true);
    const [busyId, setBusyId] = React.useState("");
    const [notice, setNotice] = React.useState("");
    const [error, setError] = React.useState("");
    const [gcEmail, setGcEmail] = React.useState("alice@example.com");
    const [gcDollars, setGcDollars] = React.useState("50.00");

    const load = React.useCallback(async () => {
      setLoading(true);
      setError("");
      try {
        const res = await apiFetch("/api/v1/admin-ops/overview");
        setData(res);
      } catch (e) {
        setError(e.message || "Failed to load operations overview");
      } finally {
        setLoading(false);
      }
    }, []);

    React.useEffect(() => { load(); }, [load]);

    async function runAction(key, url, body, successMsg) {
      setBusyId(key);
      setError("");
      setNotice("");
      try {
        const res = await apiFetch(url, { method: "POST", body: JSON.stringify(body || {}) });
        setNotice(typeof successMsg === "function" ? successMsg(res) : successMsg);
        await load();
      } catch (e) {
        setError(e.message || "Operation failed");
      } finally {
        setBusyId("");
      }
    }

    const kpis = (data && data.kpis) || {};
    const orders = (data && data.actionable_orders) || [];
    const lowStock = (data && data.low_stock) || [];
    const openRMAs = (data && data.open_rmas) || [];
    const openQuotes = (data && data.open_quotes) || [];
    const openPOs = (data && data.open_purchase_orders) || [];
    const transfers = (data && data.in_transit_transfers) || [];

    const tableStyle = { width: "100%", borderCollapse: "collapse", fontSize: 13 };
    const thStyle = { textAlign: "left", padding: "8px 10px", borderBottom: "1px solid rgba(148,163,184,0.25)", opacity: 0.75, fontWeight: 600 };
    const tdStyle = { padding: "10px", borderBottom: "1px solid rgba(148,163,184,0.12)", verticalAlign: "middle" };

    return h(
      "div",
      { style: { display: "flex", flexDirection: "column", gap: 18, padding: "4px 0" } },
      h(
        "div",
        { style: { display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 12 } },
        h(
          "div",
          null,
          h("h1", { style: { margin: 0, fontSize: 22, fontWeight: 700 } }, "Enterprise Operations Command Center"),
          h("p", { style: { margin: "4px 0 0", opacity: 0.7, fontSize: 13 } }, "Live B2C/B2B fulfillment, procurement PO receiving, inter-warehouse transfers, RMA refunds, and gift card issuance backed by Gosaz operation.Runner.")
        ),
        h(Button, { onClick: load, disabled: loading }, loading ? "Refreshing..." : "Refresh Live Data")
      ),

      notice && h("div", { role: "status", style: { padding: "10px 14px", borderRadius: 8, background: "rgba(34,197,94,0.14)", border: "1px solid rgba(34,197,94,0.4)", fontSize: 13 } }, notice),
      error && h("div", { role: "alert", style: { padding: "10px 14px", borderRadius: 8, background: "rgba(239,68,68,0.14)", border: "1px solid rgba(239,68,68,0.4)", fontSize: 13 } }, error),

      // Live KPI grid
      h(
        "div",
        { style: { display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(165px, 1fr))", gap: 12 } },
        [
          ["Live GMV", fmtMoney(kpis.gmv_cents), `${kpis.active_orders || 0} active orders`],
          ["Orders Queue", String((kpis.pending_payment || 0) + (kpis.ready_to_ship || 0)), `${kpis.pending_payment || 0} unpaid · ${kpis.ready_to_ship || 0} to ship`],
          ["Low-Stock SKUs", String(kpis.low_stock_skus || 0), `${kpis.in_transit_transfers || 0} in-transit transfers`],
          ["Open POs", String(kpis.open_purchase_orders || 0), "awaiting warehouse receipt"],
          ["B2B RFQs", String(kpis.open_quotes || 0), "quotes awaiting action"],
          ["Open RMAs", String(kpis.open_rmas || 0), `${kpis.pending_webhooks || 0} outbox webhooks`],
        ].map(([label, val, sub]) =>
          h(
            Card,
            { key: label },
            h(
              CardContent,
              { style: { paddingTop: 16 } },
              h("div", { style: { fontSize: 12, opacity: 0.7 } }, label),
              h("div", { style: { fontSize: 22, fontWeight: 700, marginTop: 4 } }, val),
              h("div", { style: { fontSize: 12, opacity: 0.6, marginTop: 2 } }, sub)
            )
          )
        )
      ),

      // Actionable Orders Queue
      h(
        Card,
        null,
        h(CardHeader, null, h(SectionHeading, null, `Actionable Order Queue (${orders.length})`)),
        h(
          CardContent,
          null,
          orders.length === 0
            ? h("div", { style: { opacity: 0.65, fontSize: 13 } }, "All caught up — no pending-payment or unshipped orders.")
            : h(
                "table",
                { style: tableStyle },
                h("thead", null, h("tr", null, ["Order #", "Status", "Payment", "Fulfillment", "Total", "Actions"].map((c) => h("th", { key: c, style: thStyle }, c)))),
                h(
                  "tbody",
                  null,
                  orders.map((o) =>
                    h(
                      "tr",
                      { key: o.id },
                      h("td", { style: tdStyle }, h("strong", null, o.order_number)),
                      h("td", { style: tdStyle }, h(Badge, null, o.status)),
                      h("td", { style: tdStyle }, o.payment_status),
                      h("td", { style: tdStyle }, o.fulfillment_status),
                      h("td", { style: tdStyle }, fmtMoney(o.total_cents)),
                      h(
                        "td",
                        { style: { ...tdStyle, display: "flex", gap: 6, flexWrap: "wrap" } },
                        o.status === "pending_payment" &&
                          h(Button, { size: "sm", disabled: busyId === `pay-${o.id}`, onClick: () => runAction(`pay-${o.id}`, `/api/v1/admin-ops/orders/${o.id}/capture`, {}, `Captured payment for ${o.order_number}`) }, busyId === `pay-${o.id}` ? "Capturing..." : "Capture Payment"),
                        ["paid", "processing", "partially_shipped"].includes(o.status) &&
                          h(Button, { size: "sm", disabled: busyId === `ship-${o.id}`, onClick: () => runAction(`ship-${o.id}`, `/api/v1/admin-ops/orders/${o.id}/ship`, { carrier: "UPS" }, `Dispatched UPS shipment for ${o.order_number}`) }, busyId === `ship-${o.id}` ? "Shipping..." : "Ship Now (UPS)"),
                        ["pending_payment", "paid", "processing"].includes(o.status) &&
                          h(Button, { size: "sm", variant: "destructive", disabled: busyId === `cancel-${o.id}`, onClick: () => runAction(`cancel-${o.id}`, `/api/v1/admin-ops/orders/${o.id}/cancel`, {}, `Cancelled ${o.order_number} & released stock`) }, "Cancel")
                      )
                    )
                  )
                )
              )
        )
      ),

      // B2B Quotes (RFQs) Queue
      h(
        Card,
        null,
        h(CardHeader, null, h(SectionHeading, null, `B2B Quote Requests / RFQs (${openQuotes.length})`)),
        h(
          CardContent,
          null,
          openQuotes.length === 0
            ? h("div", { style: { opacity: 0.65, fontSize: 13 } }, "No open B2B quotes awaiting approval or conversion.")
            : h(
                "table",
                { style: tableStyle },
                h("thead", null, h("tr", null, ["Quote #", "Company", "Status", "Quoted Total", "Actions"].map((c) => h("th", { key: c, style: thStyle }, c)))),
                h(
                  "tbody",
                  null,
                  openQuotes.map((q) =>
                    h(
                      "tr",
                      { key: q.id },
                      h("td", { style: tdStyle }, h("strong", null, q.quote_number)),
                      h("td", { style: tdStyle }, q.company_name),
                      h("td", { style: tdStyle }, h(Badge, null, q.status)),
                      h("td", { style: tdStyle }, fmtMoney(q.quoted_total_cents)),
                      h(
                        "td",
                        { style: { ...tdStyle, display: "flex", gap: 6 } },
                        q.status === "submitted" &&
                          h(Button, { size: "sm", disabled: busyId === `qa-${q.id}`, onClick: () => runAction(`qa-${q.id}`, `/api/v1/admin-ops/quotes/${q.id}/approve`, {}, `Approved B2B quote ${q.quote_number}`) }, "Approve RFQ"),
                        q.status === "approved" &&
                          h(Button, { size: "sm", disabled: busyId === `qc-${q.id}`, onClick: () => runAction(`qc-${q.id}`, `/api/v1/admin-ops/quotes/${q.id}/convert`, {}, (res) => `Converted ${q.quote_number} -> ${res.order_number}`) }, "Convert to B2B Order")
                      )
                    )
                  )
                )
              )
        )
      ),

      // Procurement Purchase Orders & In-Transit Transfers
      h(
        Card,
        null,
        h(CardHeader, null, h(SectionHeading, null, `Inbound Purchase Orders (${openPOs.length}) & Transfers (${transfers.length})`)),
        h(
          CardContent,
          null,
          openPOs.length === 0 && transfers.length === 0
            ? h("div", { style: { opacity: 0.65, fontSize: 13 } }, "No pending supplier POs or in-transit warehouse transfers.")
            : h(
                "div",
                { style: { display: "flex", flexDirection: "column", gap: 14 } },
                openPOs.length > 0 &&
                  h(
                    "table",
                    { style: tableStyle },
                    h("thead", null, h("tr", null, ["PO #", "Supplier", "Warehouse", "Status", "Total Cost", "Action"].map((c) => h("th", { key: c, style: thStyle }, c)))),
                    h(
                      "tbody",
                      null,
                      openPOs.map((po) =>
                        h(
                          "tr",
                          { key: po.id },
                          h("td", { style: tdStyle }, h("strong", null, po.po_number)),
                          h("td", { style: tdStyle }, po.supplier_name),
                          h("td", { style: tdStyle }, h(Badge, null, po.warehouse_code)),
                          h("td", { style: tdStyle }, h(Badge, null, po.status)),
                          h("td", { style: tdStyle }, fmtMoney(po.total_cost_cents)),
                          h("td", { style: tdStyle }, h(Button, { size: "sm", disabled: busyId === `po-${po.id}`, onClick: () => runAction(`po-${po.id}`, `/api/v1/admin-ops/purchase-orders/${po.id}/receive`, {}, (res) => `Received ${res.units_received} units from ${po.po_number}`) }, "Receive All"))
                        )
                      )
                    )
                  ),
                transfers.length > 0 &&
                  h(
                    "table",
                    { style: tableStyle },
                    h("thead", null, h("tr", null, ["Transfer #", "Route", "SKU", "Qty", "Action"].map((c) => h("th", { key: c, style: thStyle }, c)))),
                    h(
                      "tbody",
                      null,
                      transfers.map((t) =>
                        h(
                          "tr",
                          { key: t.id },
                          h("td", { style: tdStyle }, h("strong", null, t.transfer_number)),
                          h("td", { style: tdStyle }, `${t.from_warehouse} -> ${t.to_warehouse}`),
                          h("td", { style: tdStyle }, h("code", null, t.sku)),
                          h("td", { style: tdStyle }, t.quantity),
                          h("td", { style: tdStyle }, h(Button, { size: "sm", disabled: busyId === `tr-${t.id}`, onClick: () => runAction(`tr-${t.id}`, `/api/v1/admin-ops/transfers/${t.id}/complete`, {}, `Completed transfer ${t.transfer_number}`) }, "Complete Receipt"))
                        )
                      )
                    )
                  )
              )
        )
      ),

      // Low Stock Alerts
      h(
        Card,
        null,
        h(CardHeader, null, h(SectionHeading, null, `Low-Stock Alerts (${lowStock.length})`)),
        h(
          CardContent,
          null,
          lowStock.length === 0
            ? h("div", { style: { opacity: 0.65, fontSize: 13 } }, "All SKUs are above safety stock across warehouses.")
            : h(
                "table",
                { style: tableStyle },
                h("thead", null, h("tr", null, ["Warehouse", "SKU", "Product", "On Hand", "Reserved", "Available", "Safety", "Quick Restock"].map((c) => h("th", { key: c, style: thStyle }, c)))),
                h(
                  "tbody",
                  null,
                  lowStock.map((s) =>
                    h(
                      "tr",
                      { key: s.stock_item_id },
                      h("td", { style: tdStyle }, h(Badge, null, s.warehouse_code)),
                      h("td", { style: tdStyle }, h("code", null, s.sku)),
                      h("td", { style: tdStyle }, s.product_title),
                      h("td", { style: tdStyle }, s.on_hand),
                      h("td", { style: tdStyle }, s.reserved),
                      h("td", { style: { ...tdStyle, fontWeight: 700, color: "#ef4444" } }, s.available),
                      h("td", { style: tdStyle }, s.safety_stock),
                      h("td", { style: tdStyle }, h(Button, { size: "sm", disabled: busyId === `stock-${s.stock_item_id}`, onClick: () => runAction(`stock-${s.stock_item_id}`, `/api/v1/admin-ops/stock/${s.stock_item_id}/restock`, { delta: 25 }, `Received +25 units for ${s.sku} at ${s.warehouse_code}`) }, "+25 Receive"))
                    )
                  )
                )
              )
        )
      ),

      // Open Returns & Quick Gift Card Issuance
      h(
        Card,
        null,
        h(CardHeader, null, h(SectionHeading, null, `Open Returns / RMA Queue (${openRMAs.length})`)),
        h(
          CardContent,
          null,
          openRMAs.length === 0
            ? h("div", { style: { opacity: 0.65, fontSize: 13 } }, "No open return requests.")
            : h(
                "table",
                { style: tableStyle },
                h("thead", null, h("tr", null, ["RMA #", "Order #", "Status", "Reason", "Action"].map((c) => h("th", { key: c, style: thStyle }, c)))),
                h(
                  "tbody",
                  null,
                  openRMAs.map((r) =>
                    h(
                      "tr",
                      { key: r.id },
                      h("td", { style: tdStyle }, h("strong", null, r.rma_number)),
                      h("td", { style: tdStyle }, r.order_number),
                      h("td", { style: tdStyle }, h(Badge, null, r.status)),
                      h("td", { style: tdStyle }, r.reason),
                      h("td", { style: tdStyle }, h(Button, { size: "sm", disabled: busyId === `rma-${r.id}`, onClick: () => runAction(`rma-${r.id}`, `/api/v1/admin-ops/returns/${r.id}/refund`, {}, `Restocked & refunded ${r.rma_number}`) }, busyId === `rma-${r.id}` ? "Processing..." : "Restock & Refund"))
                    )
                  )
                )
              )
        )
      ),

      h(
        Card,
        null,
        h(CardHeader, null, h(SectionHeading, null, "Quick Gift Card Issuance")),
        h(
          CardContent,
          null,
          h(
            "form",
            {
              style: { display: "flex", gap: 10, alignItems: "flex-end", flexWrap: "wrap" },
              onSubmit: (e) => {
                e.preventDefault();
                const cents = Math.round(parseFloat(gcDollars || "0") * 100);
                if (cents > 0) {
                  runAction("gc-issue", "/api/v1/admin-ops/giftcards/issue", { recipient_email: gcEmail, initial_balance_cents: cents, note: "Issued from Ops Command Center" }, (res) => `Issued gift card ${res.code} (${fmtMoney(res.balance_cents)})`);
                }
              },
            },
            h("div", null, h("label", { htmlFor: "ops-gc-email", style: { display: "block", fontSize: 12, marginBottom: 4 } }, "Recipient Email"), h(Input, { id: "ops-gc-email", value: gcEmail, onChange: (e) => setGcEmail(e.target.value), required: true })),
            h("div", null, h("label", { htmlFor: "ops-gc-amt", style: { display: "block", fontSize: 12, marginBottom: 4 } }, "Amount (USD)"), h(Input, { id: "ops-gc-amt", type: "number", step: "0.01", min: "1", value: gcDollars, onChange: (e) => setGcDollars(e.target.value), required: true })),
            h(Button, { type: "submit", disabled: busyId === "gc-issue" }, busyId === "gc-issue" ? "Issuing..." : "Issue Gift Card")
          )
        )
      )
    );
  }

  api.registerPage(
    {
      path: "ops-center",
      title: "Ops Command Center",
      nav: { label: "Ops Command Center", group: "Operations", order: 1 },
    },
    OpsCommandCenter
  );

  api.registerWidget("commerce-pulse", function CommercePulseWidget() {
    return h(
      Card,
      null,
      h(CardHeader, null, h(SectionHeading, null, "Enterprise Ops Extension Active")),
      h(
        CardContent,
        null,
        h("p", { style: { margin: 0, fontSize: 13, opacity: 0.8 } }, "Open the Ops Command Center in the sidebar for live order capture/shipping, B2B quote approvals, supplier PO receiving, stock transfers, RMA refunds, and gift cards.")
      )
    );
  });

  function makeCentsEditor(ariaLabel) {
    return function CentsCurrencyEditor(props) {
      const cents = Number(props.value || 0);
      const [dollars, setDollars] = React.useState((cents / 100).toFixed(2));
      React.useEffect(() => {
        setDollars((Number(props.value || 0) / 100).toFixed(2));
      }, [props.value]);
      return h(
        "div",
        { style: { display: "flex", alignItems: "center", gap: 8 } },
        h("span", { style: { fontWeight: 600, opacity: 0.75 } }, "$"),
        h(Input, {
          type: "number",
          step: "0.01",
          min: "0",
          "aria-label": ariaLabel,
          value: dollars,
          disabled: props.disabled || props.readOnly,
          onChange: (e) => {
            setDollars(e.target.value);
            const parsed = Math.round(parseFloat(e.target.value || "0") * 100);
            if (!Number.isNaN(parsed) && props.onChange) props.onChange(parsed);
          },
        }),
        h("span", { style: { fontSize: 12, opacity: 0.65, whiteSpace: "nowrap" } }, `(${cents} ¢)`)
      );
    };
  }

  api.registerFieldEditor({ model: "product_variants", field: "price_cents" }, makeCentsEditor("Variant price in USD"));
  api.registerFieldEditor({ model: "company_accounts", field: "credit_limit_cents" }, makeCentsEditor("Company credit limit in USD"));

  api.registerActionForm("cancel_orders", function CancelOrdersActionForm({ ids, pending, onSubmit }) {
    const [reason, setReason] = React.useState("Customer requested cancellation");
    return h(
      "form",
      {
        onSubmit: (e) => {
          e.preventDefault();
          onSubmit({ reason });
        },
        style: { display: "flex", flexDirection: "column", gap: 12 },
      },
      h("p", { style: { margin: 0, fontSize: 13 } }, `Cancel ${ids.length} selected order(s), release reserved stock, and void/refund payments.`),
      h("label", { htmlFor: "cancel-orders-reason", style: { fontSize: 12, fontWeight: 600 } }, "Cancellation reason"),
      h(Input, { id: "cancel-orders-reason", value: reason, onChange: (e) => setReason(e.target.value), required: true }),
      h(Button, { type: "submit", variant: "destructive", disabled: pending }, pending ? "Cancelling..." : "Confirm Cancellation")
    );
  });
}
