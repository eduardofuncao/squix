// Rewrite relative docs links (./foo.md, anchors preserved) to /docs/foo for the site.
export function remarkDocLinks() {
  const visit = (node: any) => {
    if (node.type === "link" && typeof node.url === "string") {
      const m = node.url.match(/^\.?\/?([\w-]+)\.md(#[\w-]*)?$/);
      if (m) node.url = `/docs/${m[1]}${m[2] ?? ""}`;
    }
    if (node.children) node.children.forEach(visit);
  };
  return (tree: any) => visit(tree);
}
