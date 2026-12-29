import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useImageStore } from '../image'

describe('useImageStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  // ---------------------------------------------------------------------------
  // addImage
  // ---------------------------------------------------------------------------
  describe('addImage', () => {
    it('adds an image with name and tag', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      expect(store.images).toHaveLength(1)
      expect(store.images[0].fullName).toBe('nginx:latest')
      expect(store.images[0].selected).toBe(true)
    })

    it('prevents duplicate images', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('nginx', 'latest')
      expect(store.images).toHaveLength(1)
    })

    it('allows same name with different tags', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('nginx', 'alpine')
      expect(store.images).toHaveLength(2)
    })
  })

  // ---------------------------------------------------------------------------
  // batchImport
  // ---------------------------------------------------------------------------
  describe('batchImport', () => {
    it('imports multiple images from multi-line text', () => {
      const store = useImageStore()
      store.batchImport('nginx:latest\nredis:7.2\npostgres:16')
      expect(store.images).toHaveLength(3)
      expect(store.images[0].fullName).toBe('nginx:latest')
      expect(store.images[1].fullName).toBe('redis:7.2')
      expect(store.images[2].fullName).toBe('postgres:16')
    })

    it('handles blank lines and trims whitespace', () => {
      const store = useImageStore()
      store.batchImport('  nginx:latest  \n\n  redis:7.2  \n')
      expect(store.images).toHaveLength(2)
    })

    it('deduplicates within batch input', () => {
      const store = useImageStore()
      store.batchImport('nginx:latest\nnginx:latest\nredis:7.2')
      expect(store.images).toHaveLength(2)
    })

    it('deduplicates against existing images', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.batchImport('nginx:latest\nredis:7.2')
      expect(store.images).toHaveLength(2)
    })

    it('defaults to latest tag when no tag specified', () => {
      const store = useImageStore()
      store.batchImport('nginx')
      expect(store.images).toHaveLength(1)
      expect(store.images[0].name).toBe('nginx')
      expect(store.images[0].tag).toBe('latest')
      expect(store.images[0].fullName).toBe('nginx:latest')
    })

    it('handles registry with port in image name', () => {
      const store = useImageStore()
      store.batchImport('localhost:5000/myimage:v1')
      expect(store.images).toHaveLength(1)
      expect(store.images[0].name).toBe('localhost:5000/myimage')
      expect(store.images[0].tag).toBe('v1')
    })

    it('handles empty string', () => {
      const store = useImageStore()
      store.batchImport('')
      expect(store.images).toHaveLength(0)
    })

    it('parses image name with trailing colon but no tag', () => {
      const store = useImageStore()
      store.batchImport('nginx:')
      // parseImageName returns tag after colon, which is empty string -> 'latest'
      expect(store.images[0].tag).toBe('latest')
    })
  })

  // ---------------------------------------------------------------------------
  // removeImage
  // ---------------------------------------------------------------------------
  describe('removeImage', () => {
    it('removes image at index', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.removeImage(0)
      expect(store.images).toHaveLength(1)
      expect(store.images[0].fullName).toBe('redis:7.2')
    })
  })

  // ---------------------------------------------------------------------------
  // clearAll
  // ---------------------------------------------------------------------------
  describe('clearAll', () => {
    it('removes all images', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.clearAll()
      expect(store.images).toHaveLength(0)
    })
  })

  // ---------------------------------------------------------------------------
  // toggleSelect / selectAll / deselectAll / selectedImages
  // ---------------------------------------------------------------------------
  describe('selection', () => {
    it('toggleSelect flips selection', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      expect(store.images[0].selected).toBe(true)
      store.toggleSelect(0)
      expect(store.images[0].selected).toBe(false)
      store.toggleSelect(0)
      expect(store.images[0].selected).toBe(true)
    })

    it('selectAll marks all selected', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.toggleSelect(0)
      expect(store.images[0].selected).toBe(false)
      store.selectAll()
      expect(store.selectedImages).toHaveLength(2)
    })

    it('deselectAll marks all unselected', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.addImage('redis', '7.2')
      store.deselectAll()
      expect(store.selectedImages).toHaveLength(0)
    })
  })

  // ---------------------------------------------------------------------------
  // setRemoteExists
  // ---------------------------------------------------------------------------
  describe('setRemoteExists', () => {
    it('sets remoteExists flag on matching image', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.setRemoteExists('nginx:latest', true)
      expect(store.images[0].remoteExists).toBe(true)
    })

    it('does nothing for non-matching image', () => {
      const store = useImageStore()
      store.addImage('nginx', 'latest')
      store.setRemoteExists('redis:7.2', true)
      expect(store.images[0].remoteExists).toBeUndefined()
    })
  })
})

it('merges Docker results without discarding manual selections or tags', () => {
  setActivePinia(createPinia())
  const store = useImageStore()
  store.batchImport('app:1\napp:2')
  store.mergeLocal([{name:'app',tag:'2',size:123},{name:'other',tag:'3',size:42}])
  expect(store.selectedImages.map(i=>i.fullName)).toEqual(['app:1','app:2'])
  expect(store.images.map(i=>i.localExists)).toEqual([false,true,true])
})
