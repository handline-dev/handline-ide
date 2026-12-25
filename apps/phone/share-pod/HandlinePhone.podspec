Pod::Spec.new do |s|
  s.name           = 'HandlinePhone'
  s.version        = '0.0.1'
  s.summary        = 'The Go client of Handline as a framework alone, for the Share extension'
  s.author         = ''
  s.homepage       = 'https://handline.dev'
  s.platforms      = { :ios => '16.4' }
  s.source         = { git: '' }
  s.static_framework = true
  s.source_files = 'Empty.m'
  s.vendored_frameworks = 'Phone.xcframework'
end
