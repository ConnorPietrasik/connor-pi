package cli

import ()

const appendEntryCostExtension = `export default function (pi) {
  pi.registerCommand("append_many", {
    description: "Append entries and report the map writes they cost",
    handler: async (args, ctx) => {
      const appends = Number(args);
      ctx.sessionManager.getEntries();
      const realSet = Map.prototype.set;
      let sets = 0;
      Map.prototype.set = function (...values) { sets++; return realSet.apply(this, values); };
      try {
        for (let i = 0; i < appends; i++) pi.appendEntry("bulk", { i });
      } finally {
        Map.prototype.set = realSet;
      }
      const bulk = ctx.sessionManager.getEntries().filter((entry) => entry.customType === "bulk");
      const leaf = ctx.sessionManager.getLeafId();
      ctx.ui.notify("appended=" + bulk.length + " sets=" + sets + " leafIsLast=" + (leaf === bulk[bulk.length - 1].id) + " chained=" + bulk.every((entry, index) => index === 0 || entry.parentId === bulk[index - 1].id), "info");
    },
  });
}
`
