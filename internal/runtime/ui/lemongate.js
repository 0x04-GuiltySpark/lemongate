// Select the configured local account; AuthCrunch owns the password checkpoint.
const localLogin = document.querySelector('form[data-local-auto]');
if (localLogin) localLogin.requestSubmit();
