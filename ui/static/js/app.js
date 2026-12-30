// Show 422 responses: the server answers invalid forms with the form
// and its validation errors, which htmx would otherwise discard.
document.addEventListener("htmx:beforeSwap", function (event) {
    if (event.detail.xhr.status === 422) {
        event.detail.shouldSwap = true;
        event.detail.isError = false;
    }
});
