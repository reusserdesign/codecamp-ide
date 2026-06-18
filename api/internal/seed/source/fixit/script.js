let count = 0;

const label = document.getElementById("count");
const button = document.getElementById("add");

button.addEventListener("click", () => {
  count += 1;
  label.textContent = count;
});
