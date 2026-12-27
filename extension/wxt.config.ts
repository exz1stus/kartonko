import { defineConfig } from "wxt";

export default defineConfig({
    manifest: {
        name: "Kartonko",
        permissions: ["contextMenus", "notifications", "scripting", "activeTab", "storage", "alarms", "offscreen"],
        // Also makes the browser send the login cookie.
        host_permissions: ["https://api.kartonko.lol/*"],
        // Images are often on another domain than the page. Asked for on first use,
        // like access to another server.
        optional_host_permissions: ["<all_urls>"],
        // Keeps the ID the same everywhere. The backend only allows this ID, see
        // extensionOrigin in backend/internal/api/middleware.go.
        key: "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAyOki/5gnDJHVswF4UgJJHYNC1KNb8RTvNQ/7plH0KgfnUdcIdXV0gL5m0ODkpXZwbCov6NMNEVbGyWPcHjT8mD9RIDKsMi1Viqvl40AKO9W7u64bUqZHdGgv1ixfLtZ4oU4/fjXYkpu4nNemiwj5sdmOTaLwj8YqUvKaLewUie4eu8bBaoRbLiQmmoRLBQ5SmY+wj/ZXSr3UfawlY7BYfdGrGQGmM6l89MpJo8sJVXwZFMomS1d3tRMK7C0RnZ+xVPfbVSWyRnKcvWl8FF5Ed5t+zYTnFsCGfzBO4fpU7KKst+BGJNCmh5qxNGrLr74DKYvoh+v5aKKiK4tXxxyY1wIDAQAB",
    },
});
