export interface PredefinedProduct {
  id: string
  sku: string
  name_ml: string
  name_en: string
  default_rupees: number
  image_url: string
}

export const PREDEFINED_PRODUCTS: PredefinedProduct[] = [
  { id: 'dates', sku: 'DATES-PACK', name_ml: 'ഈന്തപ്പഴം (Dates Pack)', name_en: 'Dates Pack', default_rupees: 300, image_url: '/products/dates.png' },
  { id: 'cardamom', sku: 'CARDAMOM-100', name_ml: 'ഏലക്കായ', name_en: 'Cardamom', default_rupees: 350, image_url: '/products/cardamom.png' },
  { id: 'tea', sku: 'TEA-500', name_ml: 'ചായപ്പൊടി', name_en: 'Tea Powder', default_rupees: 220, image_url: '/products/tea.png' },
  { id: 'coffee', sku: 'COFFEE-250', name_ml: 'കാപ്പിപ്പൊടി', name_en: 'Coffee Powder', default_rupees: 200, image_url: '/products/coffee.png' },
  { id: 'coconut-oil', sku: 'COCONUT-OIL-1L', name_ml: 'വെളിച്ചെണ്ണ', name_en: 'Coconut Oil', default_rupees: 280, image_url: '/products/coconut-oil.png' },
  { id: 'ghee', sku: 'GHEE-250', name_ml: 'പശുവിൻ നെയ്യ്', name_en: 'Pure Ghee', default_rupees: 260, image_url: '/products/ghee.png' },
  { id: 'honey', sku: 'HONEY-250', name_ml: 'തേൻ', name_en: 'Pure Honey', default_rupees: 350, image_url: '/products/honey.png' },
  { id: 'nuts-kit', sku: 'NUTS-KIT', name_ml: 'നട്സ് കിറ്റ്', name_en: 'Nuts Kit', default_rupees: 600, image_url: '/products/nuts-kit.png' },
  { id: 'biriyani-kit', sku: 'BIRIYANI-KIT', name_ml: 'ബിരിയാണി കിറ്റ്', name_en: 'Biriyani Kit', default_rupees: 650, image_url: '/products/biriyani-kit.png' },
  { id: 'payasam-kit', sku: 'PAYASAM-KIT', name_ml: 'പായസം കിറ്റ്', name_en: 'Payasam Kit', default_rupees: 300, image_url: '/products/payasam-kit.png' },
  { id: 'spice-combo', sku: 'SPICE-COMBO', name_ml: 'മസാല കോംബോ', name_en: 'Spice Combo', default_rupees: 320, image_url: '/products/spice-combo.png' },
  { id: 'ration-kit', sku: 'RATION-KIT', name_ml: 'ഫാമിലി റേഷൻ കിറ്റ്', name_en: 'Family Ration Kit', default_rupees: 1000, image_url: '/products/ration-kit.png' },
]
