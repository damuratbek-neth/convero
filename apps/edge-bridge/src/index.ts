export default {
  async fetch(request: Request): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/health") {
      return Response.json({ status: "ok", service: "edge-bridge" });
    }
    return new Response(null, { status: 404 });
  },
} satisfies ExportedHandler;
