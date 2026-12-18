const REFRESH_MS = 60_000;

const calendar = document.querySelector("#calendar");
const dialog = document.querySelector("#book");
const form = dialog.querySelector("form");

// Shows the server's answer in errorElement when the request is refused.
async function send(method, url, body, errorElement) {
    errorElement.textContent = "";
    try {
        const response = await fetch(url, { method, body });
        if (response.ok) return true;
        errorElement.textContent = await response.text();
    } catch {
        errorElement.textContent = "the calendar cannot be reached, try again";
    }
    return false;
}

// Replaces only the content, to keep the scroll position.
async function refresh() {
    const response = await fetch(location.href);
    if (!response.ok) return;
    const page = new DOMParser().parseFromString(await response.text(), "text/html");
    const fresh = page.querySelector("#calendar");
    Object.assign(calendar.dataset, fresh.dataset);
    calendar.replaceChildren(...fresh.childNodes);
}

function openForm({ server, day }) {
    const { today, hour } = calendar.dataset;
    form.reset();
    if (server) form.server.value = server;
    form.day.min = today;
    form.day.value = day ?? today;
    form.expected_end.min = form.day.value;
    form.time.value = form.day.value === today ? hour : "09:00";
    form.username.value = localStorage.getItem("username") ?? "";
    form.querySelector(".error").textContent = "";
    dialog.showModal();
}

document.addEventListener("click", async (event) => {
    const button = event.target.closest("button");
    if (!button) return;

    if ("book" in button.dataset) {
        openForm(button.dataset);
    } else if ("close" in button.dataset) {
        dialog.close();
    } else if (button.dataset.url) {
        const { method, url } = button.dataset;
        const errorElement = button.closest("article").querySelector(".error");
        button.disabled = true;
        if (await send(method, url, null, errorElement)) await refresh();
        button.disabled = false;
    }
});

form.day.addEventListener("change", () => {
    form.expected_end.min = form.day.value;
});

form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const booking = new URLSearchParams(new FormData(form));
    if (await send("POST", "/bookings", booking, form.querySelector(".error"))) {
        localStorage.setItem("username", form.username.value);
        location.href = `/?week=${form.day.value}`;
    }
});

setInterval(() => {
    const isReading = document.querySelector("dialog[open], :popover-open");
    if (!document.hidden && !isReading) refresh().catch(() => {});
}, REFRESH_MS);

// On a small screen, start from today
const today = calendar.querySelector(".today");
if (today) calendar.scrollLeft = today.offsetLeft;
