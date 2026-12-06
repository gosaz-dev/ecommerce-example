export default function register(api) {
  const e = api.react.createElement;

  function SalesSparkline() {
    return e(
      "div",
      { className: "shop-dashboard-sales-sparkline" },
      e("h3", null, "Sales sparkline"),
      e("p", null, "Weekly sales trend placeholder.")
    );
  }

  api.registerWidget("sales-sparkline", SalesSparkline);
}
