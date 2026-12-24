const spanish={
 "Five-second Radio Image Exchange System":"Intercambio de imágenes por radio en cinco segundos",
 "Help":"Ayuda",
 "An audio cable usually gives a cleaner signal than a speaker and microphone.":"Un cable de audio suele dar una señal más limpia que el parlante y el micrófono.",
 "Transmit":"Transmitir",
 "Enter your callsign and open a photo.":"Ingresá tu indicativo y abrí una foto.",
 "Start with Robust. If reception is reliable, try Balanced and then Detailed for higher quality.":"Empezá con Robusto. Si las imágenes llegan bien, probá Equilibrado y después Detallado para mejorar la calidad.",
 "Select “Encode and test WAV”.":"Elegí “Codificar y probar WAV”.",
 "Hold PTT while you play all five seconds of audio.":"Mantené presionado el PTT mientras reproducís los cinco segundos de audio.",
 "Receive":"Recibir",
 "FRIES detects the mode automatically. “TX mode” only affects transmission.":"FRIES detecta el modo automáticamente. El selector “Modo TX” solo afecta la transmisión.",
 "Before the signal starts, select “Continual mode” and allow microphone access.":"Antes de que empiece la señal, seleccioná “Modo continuo” y permití el acceso al micrófono.",
 "Look for the image under “Received images”.":"Buscá la imagen en “Imágenes recibidas”.",
 "Callsign":"Indicativo",
 "TX mode":"Modo TX",
 "Robust · QPSK":"Robusto · QPSK",
 "Balanced · 16-QAM":"Equilibrado · 16-QAM",
 "Detailed · 64-QAM":"Detallado · 64-QAM",
 "Source image":"Imagen original",
 "Open photo":"Abrir foto",
 "Color bars":"Barras",
 "Restore color bars":"Restaurar barras de color",
 "Add text":"Agregar texto",
 "Edit text":"Editar texto",
 "Text on image":"Texto sobre la imagen",
 "Remove text":"Quitar texto",
 "Resize text":"Cambiar tamaño del texto",
 "Move or edit text":"Mover o editar texto",
 "Done":"Listo",
 "Encode and test WAV":"Codificar y probar WAV",
 "Save WAV":"Guardar WAV",
 "Decoded image":"Imagen recibida",
 "Image decoded from the audio":"Imagen decodificada del audio",
 "Save PNG":"Guardar PNG",
 "Continual mode":"Modo continuo",
 "Open WAV":"Abrir WAV",
 "Record input":"Grabar audio",
 "Save input WAV":"Guardar grabación",
 "Frame received":"Progreso de la recepción",
 "Microphone peak level in dBFS":"Nivel máximo del micrófono en dBFS",
 "Received images":"Imágenes recibidas",
 "Clear history":"Borrar historial",
 "Received image":"Imagen recibida",
 "Close":"Cerrar",
 "Build ":"Versión ",
 "Image received from %s":"Imagen recibida de %s",
 "Remove all received images from this browser?":"¿Borrar todas las imágenes recibidas de este navegador?",
 "Some images are only available in this tab. Save them before closing it.":"Algunas imágenes solo están disponibles en esta pestaña. Guardalas antes de cerrarla.",
 "Could not clear the image history.":"No se pudo borrar el historial.",
 "Encoding…":"Codificando…",
 "Decoding…":"Decodificando…",
 "Input %s":"Entrada %s",
 "Peak %s":"Pico %s",
 "Recording complete":"Grabación finalizada",
 "Opening microphone…":"Abriendo micrófono…",
 "Microphone unavailable":"Micrófono no disponible",
 "Recording…":"Grabando…",
 "Stop listening":"Dejar de escuchar",
 "Stop and decode":"Detener y decodificar",
 "Listening stopped":"Escucha finalizada",
 "Listening…":"Escuchando…",
 "Receiving…":"Recibiendo…",
 "Checking frame…":"Verificando trama…",
 "%s received · %s missed":"Recibidas %s · Perdidas %s",
 "Choose a JPEG or PNG.":"Elegí una imagen JPEG o PNG.",
 "Choose a photo up to 24 megapixels.":"Elegí una foto de hasta 24 megapíxeles.",
 "Could not open image.":"No se pudo abrir la imagen.",
 "Radio unavailable. Reload the page.":"Radio no disponible. Volvé a cargar la página.",
 "Input too large (20 MiB maximum)":"El archivo supera el límite de 20 MiB.",
 "QPSK requires separate streams":"QPSK necesita un flujo por cuadrante.",
 "Invalid tile size":"Tamaño de cuadrante no válido.",
 "Tiles require QPSK":"Los cuadrantes requieren QPSK.",
 "Invalid profile or payload size":"Modo o tamaño de datos no válido.",
 "Unknown transmit mode":"Modo de transmisión desconocido.",
 "Invalid frame dimensions":"Dimensiones de imagen no válidas.",
 "Invalid caption":"Texto de imagen no válido.",
 "Missing AV1 encoder":"Falta el codificador AV1.",
 "Unknown radio operation":"Operación de radio desconocida.",
 "Scan up to one second of microphone audio":"El análisis admite hasta un segundo de audio.",
 "Invalid AV1 image":"Imagen AV1 no válida",
 "AV1 encoding failed":"Falló la codificación AV1",
 "No decodable AV1 tiles":"No se pudo decodificar ningún cuadrante.",
 "Inconsistent tile dimensions":"Los cuadrantes tienen tamaños distintos.",
 "Enter a callsign of 1–12 letters, digits or slashes":"Usá de 1 a 12 letras, números o barras en el indicativo.",
 "Use a 16-bit PCM WAV (mono or stereo, 8–96 kHz)":"Usá un WAV PCM de 16 bits (mono o estéreo, 8–96 kHz).",
 "Use a recording up to 30 seconds long":"Usá una grabación de hasta 30 segundos.",
 "Frame check failed":"Falló la verificación de la trama",
 "No start marker detected":"No se detectó el inicio de la trama",
 "Recording ended early":"La grabación terminó antes de tiempo",
 "Lost frame timing":"Se perdió la sincronización de la trama"
}

function translate(message){
 if(document.documentElement.lang!=="es")return message
 if(Object.hasOwn(spanish,message))return spanish[message]
 return message
  .replace(/^Recording too short /,"Grabación demasiado corta ")
  .replace(/^Cannot fit image in (\d+) bytes$/,"La imagen supera los $1 bytes.")
}

// Keep the original labels so switching languages preserves a live reception.
const labels=new Map()
function setLabel(node,message,...values){
 labels.set(node,[message,...values])
 let i=0
 node.textContent=translate(message).replace(/%s/g,()=>values[i++])
}

const languages=document.querySelectorAll("#language button")
function selectLanguage(lang){
 document.documentElement.lang=lang
 for(const button of languages)button.setAttribute("aria-pressed",button.lang===lang)
 for(const [node,args] of labels)setLabel(node,...args)
 document.title="FRIES · "+translate("Five-second Radio Image Exchange System")
}

let preference
try{preference=localStorage.getItem("fries.language")}catch{}
function detectLanguage(){
 const locale=navigator.languages?.find(s=>/^(en|es)(-|$)/i.test(s))||navigator.language
 selectLanguage(["en","es"].includes(preference)?preference:/^es(-|$)/i.test(locale)?"es":"en")
}
for(const button of languages)button.onclick=()=>{
 preference=button.lang
 try{localStorage.setItem("fries.language",preference)}catch{}
 selectLanguage(preference)
}
for(const node of document.querySelectorAll("header p,#help,label,option,h2,#guide p,#guide li,main button,main a,footer span")){
 for(const child of node.childNodes){
  if(child.nodeType===Node.TEXT_NODE&&Object.hasOwn(spanish,child.data)){
   setLabel(node.childElementCount?child:node,child.data)
  }
 }
}
for(const node of document.querySelectorAll("main [alt],main [title],main [aria-label]")){
 for(const name of ["alt","title","aria-label"]){
  const attr=node.getAttributeNode(name)
  if(attr)setLabel(attr,attr.value)
 }
}
detectLanguage()
window.addEventListener("languagechange",detectLanguage)
