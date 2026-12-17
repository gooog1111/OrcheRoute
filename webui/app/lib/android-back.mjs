export const androidBackEvent = "orcheroute:back";

export const androidBackPriority = Object.freeze({ settings: 10, dialog: 20, operation: 30 });

// One Back press closes just the top layer. Registering a new layer at the
// same priority makes it topmost without reordering on ordinary re-renders.
export function createAndroidBackStack() {
  const entries = [];
  return {
    register(priority, close) {
      const entry = { priority, close };
      entries.push(entry);
      return () => {
        const index = entries.indexOf(entry);
        if (index !== -1) entries.splice(index, 1);
      };
    },
    handle() {
      let top;
      for (const entry of entries) {
        if (!top || entry.priority >= top.priority) top = entry;
      }
      if (!top) return false;
      top.close();
      return true;
    },
  };
}
