export class Countdown {
  remaining = $state(0);
  #interval: ReturnType<typeof setInterval> | undefined;

  start(seconds: number) {
    this.stop();
    this.remaining = seconds;

    this.#interval = setInterval(() => {
      this.remaining -= 1;
      if (this.remaining <= 0) this.stop();
    }, 1000);
  }

  stop() {
    clearInterval(this.#interval);
    this.#interval = undefined;
  }
}
