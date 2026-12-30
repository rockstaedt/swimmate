// App behavior lives here instead of inline scripts, so the Content
// Security Policy can forbid inline JavaScript.

// Show 422 responses: the server answers invalid forms with the form
// and its validation errors, which htmx would otherwise discard.
document.addEventListener("htmx:beforeSwap", function (event) {
    if (event.detail.xhr.status === 422) {
        event.detail.shouldSwap = true;
        event.detail.isError = false;
    }
});

// Navigation dropdown. The listeners are attached to the document once,
// so they keep working when htmx swaps the page body.
function navParts() {
    return {
        icon: document.querySelector(".nav-icon"),
        dropdown: document.querySelector(".nav-items"),
    };
}

document.addEventListener("click", function (event) {
    const nav = navParts();
    if (!(nav.icon && nav.dropdown)) {
        return;
    }

    if (nav.icon.contains(event.target)) {
        nav.icon.classList.toggle("spin");
        const isHidden = nav.dropdown.style.display === "none" || nav.dropdown.style.display === "";
        nav.dropdown.style.display = isHidden ? "block" : "none";
        return;
    }

    if (!nav.dropdown.contains(event.target)) {
        nav.dropdown.style.display = "none";
        nav.icon.classList.remove("spin");
    }
});

// Swim rows open the edit page on click, Enter or Space.
document.addEventListener("click", function (event) {
    const row = event.target.closest(".swim-row[data-href]");
    if (row) {
        window.location.href = row.dataset.href;
    }
});

document.addEventListener("keydown", function (event) {
    const row = event.target.closest(".swim-row[data-href]");
    if (row && event.target === row && (event.key === "Enter" || event.key === " ")) {
        event.preventDefault();
        window.location.href = row.dataset.href;
    }
});

// Chart bars carry their values in data attributes, because the CSP
// blocks inline style attributes.
function sizeBars(root) {
    root.querySelectorAll(".bar[data-value]").forEach(function (bar) {
        bar.style.setProperty("--value", bar.dataset.value);
        bar.style.setProperty("--max", bar.dataset.max);
    });
}

// Fade out the flash message after two seconds.
function fadeFlash() {
    window.setTimeout(function () {
        const flash = document.querySelector(".flash");
        if (!flash) {
            return;
        }

        flash.style.animationName = "fadeOut";
        flash.style.animationDuration = "2s";
        flash.style.animationFillMode = "forwards";

        const flashText = flash.querySelector("span");
        if (flashText) {
            flashText.style.maxHeight = "0";
        }

        flash.addEventListener("animationend", function () {
            flash.parentElement.remove();
        });
    }, 2000);
}

function initPage() {
    sizeBars(document);
    fadeFlash();
}

document.addEventListener("DOMContentLoaded", initPage);

document.addEventListener("htmx:afterSwap", function (event) {
    if (event.detail.target === document.body) {
        initPage();
    } else {
        sizeBars(event.detail.target);
    }
});
