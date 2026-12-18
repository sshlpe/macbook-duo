// Escaneo de QR con la cámara trasera dentro de la PWA (getUserMedia + jsQR).
import jsQR from "jsqr";

export interface Scanner {
  stop(): void;
}

export async function startScanner(video: HTMLVideoElement, onText: (text: string) => boolean): Promise<Scanner> {
  const stream = await navigator.mediaDevices.getUserMedia({
    video: { facingMode: { ideal: "environment" }, width: { ideal: 1280 } },
    audio: false,
  });
  video.srcObject = stream;
  video.setAttribute("playsinline", "");
  video.muted = true;
  await video.play();

  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d", { willReadFrequently: true })!;
  let stopped = false;
  let raf = 0;

  const tick = () => {
    if (stopped) return;
    const w = video.videoWidth, h = video.videoHeight;
    if (w && h) {
      // Basta con ~720 px en el lado mayor y es mucho más rápido.
      const scale = Math.min(1, 720 / Math.max(w, h));
      canvas.width = Math.round(w * scale);
      canvas.height = Math.round(h * scale);
      ctx.drawImage(video, 0, 0, canvas.width, canvas.height);
      const img = ctx.getImageData(0, 0, canvas.width, canvas.height);
      const found = jsQR(img.data, img.width, img.height, { inversionAttempts: "dontInvert" });
      if (found?.data && onText(found.data)) {
        scanner.stop();
        return;
      }
    }
    raf = requestAnimationFrame(tick);
  };
  raf = requestAnimationFrame(tick);

  const scanner: Scanner = {
    stop() {
      stopped = true;
      cancelAnimationFrame(raf);
      for (const t of stream.getTracks()) t.stop();
      video.srcObject = null;
    },
  };
  return scanner;
}
