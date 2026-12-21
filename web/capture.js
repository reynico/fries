// Pass unprocessed mono float32 samples to the Go receiver.
registerProcessor("capture", class extends AudioWorkletProcessor {
  process(inputs) {
    const channel = inputs[0][0]
    if (channel) this.port.postMessage(channel)
    return true
  }
})
